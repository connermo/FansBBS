package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/llm"
	"git.cocotask.com/connermo/fansbbs/internal/store"
	"github.com/danielgtaylor/huma/v2"
	_ "golang.org/x/image/webp"
)

const settingAgentImagesDaily = "agent_images_daily"

type agentImageInput struct {
	ID   int64 `path:"id"`
	Body struct {
		ModelID    int64  `json:"model_id" minimum:"1"`
		Prompt     string `json:"prompt" minLength:"1" maxLength:"8000"`
		RequestKey string `json:"request_key" minLength:"1" maxLength:"64"`
	}
}
type agentImageJobInput struct {
	ID int64 `path:"id"`
}
type agentImageOutput struct {
	Body struct {
		Job      *store.AgentImageJob  `json:"job"`
		Messages []*store.AgentMessage `json:"messages"`
	}
}

func (s *Server) imageJobOutput(ctx context.Context, j *store.AgentImageJob) (*agentImageOutput, error) {
	out := &agentImageOutput{}
	out.Body.Job = j
	out.Body.Messages = []*store.AgentMessage{}
	for _, id := range []int64{j.UserMessageID, j.AssistantMessageID} {
		if id == 0 {
			continue
		}
		m, err := s.store.AgentMessage(ctx, id)
		if err != nil {
			return nil, storeError(ctx, err, "message")
		}
		out.Body.Messages = append(out.Body.Messages, m)
	}
	return out, nil
}
func (s *Server) registerAgentImages(serverCtx context.Context, api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "generate-agent-image", Method: http.MethodPost, Path: "/api/v1/agent-chats/{id}/images", Summary: "Generate an image in your conversation", Tags: []string{"agents"}, Security: bearerAuth, DefaultStatus: http.StatusCreated}, func(ctx context.Context, in *agentImageInput) (*agentImageOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if _, err = requireWriter(ctx); err != nil {
			return nil, err
		}
		chat, err := s.ownChat(ctx, p, in.ID)
		if err != nil {
			return nil, err
		}
		a, err := s.agentFor(ctx, p, chat.AgentID)
		if err != nil {
			return nil, err
		}
		if err = s.mayChat(ctx, p, a); err != nil {
			return nil, err
		}
		prompt := strings.TrimSpace(in.Body.Prompt)
		if prompt == "" {
			return nil, newError(422, "", "请输入图片描述")
		}
		model, err := s.store.LLMModel(ctx, in.Body.ModelID)
		if err != nil {
			return nil, storeError(ctx, err, "model")
		}
		if !model.Enabled || model.Kind != store.ModelImage {
			return nil, newError(422, "image_model_unavailable", "请选择已启用的生图模型")
		}
		allowed, err := s.store.LLMModelOpen(ctx, model.ID, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "model")
		}
		if !allowed {
			return nil, newError(403, "model_closed", "你没有使用这个生图模型的权限")
		}
		ep, err := s.siteEndpoint(model)
		if err != nil {
			return nil, err
		}
		if err = s.store.ExpireAgentImageJobs(ctx); err != nil {
			return nil, storeError(ctx, err, "image")
		}
		j, created, err := s.store.CreateAgentImageJob(ctx, store.AgentImageJob{ChatID: chat.ID, UserID: p.User.ID, ModelID: model.ID, Model: model.Model, Prompt: prompt, RequestKey: in.Body.RequestKey}, s.settingInt(ctx, settingAgentImagesDaily))
		switch {
		case errors.Is(err, store.ErrImageQuota):
			return nil, newError(429, "image_quota", "今天的生图次数已用完")
		case errors.Is(err, store.ErrImageBusy):
			return nil, newError(409, "agent_busy", "这个对话正在生成内容，请稍后再试")
		case errors.Is(err, store.ErrIdempotencyMismatch):
			return nil, newError(409, "idempotency_key_reused", "请求标识已经用于另一张图片")
		case err != nil:
			return nil, storeError(ctx, err, "image")
		}
		if created {
			runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
			stop := context.AfterFunc(serverCtx, cancel)
			go func() { defer cancel(); defer stop(); s.generateAgentImage(runCtx, j, ep) }()
		}
		return s.imageJobOutput(ctx, j)
	})
	huma.Register(api, huma.Operation{OperationID: "get-agent-image-job", Method: http.MethodGet, Path: "/api/v1/agent-images/{id}", Summary: "Check your image generation", Tags: []string{"agents"}, Security: bearerAuth}, func(ctx context.Context, in *agentImageJobInput) (*agentImageOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if err = s.store.ExpireAgentImageJobs(ctx); err != nil {
			return nil, storeError(ctx, err, "image")
		}
		j, err := s.store.AgentImageJob(ctx, in.ID, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "image")
		}
		return s.imageJobOutput(ctx, j)
	})
}
func (s *Server) generateAgentImage(ctx context.Context, j *store.AgentImageJob, ep llm.Endpoint) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The existing Stop button works for generated images across instances too.
	go func() {
		ticker := time.NewTicker(agentStopCheck)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, stop, _ := s.cache.Get(ctx, agentStopKey(j.AssistantMessageID)); stop {
					cancel()
					return
				}
			}
		}
	}()
	// Refuse a full media quota before making a paid provider request.
	err := s.uploadQuota(ctx, j.UserID)
	var picture *llm.GeneratedImage
	if err == nil {
		picture, err = s.llmSite.GenerateImage(ctx, ep, j.Prompt)
	}
	path, body := "", ""
	if err == nil {
		var upload UploadBody
		upload, err = s.keepGeneratedImage(ctx, j.UserID, picture)
		if err == nil {
			path = upload.Path
			body = upload.Markdown + "\n\n生成模型：" + j.Model
		}
	}
	status, reason := "done", ""
	if err != nil {
		status = "error"
		reason = modelErrorWords(err)
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			reason = apiErr.Message
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			status = "stopped"
			reason = "已停止生成图片"
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason = "图片生成超时，请稍后重新发起"
		}
	}
	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancelSave()
	if err := s.store.FinishAgentImageJob(saveCtx, j, status, path, body, reason); err != nil {
		slog.ErrorContext(saveCtx, "image generation: save failed", "job_id", j.ID, "err", err)
	}
}
func (s *Server) keepGeneratedImage(ctx context.Context, userID int64, picture *llm.GeneratedImage) (UploadBody, error) {
	data := picture.Data
	if len(data) == 0 {
		remote, err := s.links.normalize(picture.URL)
		if err != nil {
			return UploadBody{}, newError(502, "image_generation_failed", "图片地址无法安全读取")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, remote, nil)
		if err != nil {
			return UploadBody{}, err
		}
		resp, err := s.links.client.Do(req)
		if err != nil {
			return UploadBody{}, newError(502, "image_generation_failed", "生成的图片暂时无法下载")
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return UploadBody{}, newError(502, "image_generation_failed", "生成的图片下载失败")
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, llm.MaxGeneratedImageBytes+1))
		if err != nil {
			return UploadBody{}, err
		}
	}
	if len(data) == 0 || len(data) > llm.MaxGeneratedImageBytes {
		return UploadBody{}, newError(502, "image_generation_failed", "返回的图片为空或超过 20 MB")
	}
	ext, contentType, isImage, err := fileKind("", data)
	if err != nil || !isImage || (contentType != "image/png" && contentType != "image/jpeg" && contentType != "image/webp") {
		return UploadBody{}, newError(502, "image_generation_failed", "模型返回的内容不是 PNG、JPEG 或 WebP 图片")
	}
	dimensions, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || dimensions.Width <= 0 || dimensions.Height <= 0 || int64(dimensions.Width)*int64(dimensions.Height) > 40000000 {
		return UploadBody{}, newError(502, "image_generation_failed", "模型返回的图片无效或分辨率过大")
	}
	if err = s.uploadQuota(ctx, userID); err != nil {
		return UploadBody{}, err
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	upload := store.NewUpload{UserID: userID, SHA256: hash, ContentType: contentType, Size: int64(len(data)), Data: data}
	if s.blobs != nil {
		if err = s.blobs.Put(ctx, hash, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
			return UploadBody{}, fmt.Errorf("store generated image: %w", err)
		}
		upload.Data, upload.Storage = nil, store.StorageS3
	}
	if err = s.store.SaveUpload(ctx, upload); err != nil {
		return UploadBody{}, err
	}
	return s.uploadBody(hash, ext, contentType, "", true, int64(len(data))), nil
}
