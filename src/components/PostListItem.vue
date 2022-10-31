<script lang="ts" setup>
import { ElemeFilled } from "@element-plus/icons-vue";
</script>
<template>
  <div class="post-item">
    <!-- <div class="avatar">
      <el-icon size="60px"><ElemeFilled /></el-icon>
    </div> -->
    <div class="post-detail">
      <div class="post-title">树莓派官方系统终于正式支持64位</div>
      <div class="post-line">
        <span class="author">Conner Mo</span>
        <span class="publish-time">22分钟之前</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.post-item {
  height: 60px;
  margin: 10px 0;
  padding: 0px 10px;
}
.post-detail {
  height: 100%;
  margin-left: 0px;
}
.post-title {
  font-size: 14px;
  font-weight: bold;
  vertical-align: top;
  height: 40px;
}
.post-line {
  position: relative;
}
.author {
  font-size: 13px;
  color: grey;
  float: left;
}
.publish-time {
  font-size: 13px;
  color: grey;
  float: right;
}
.avatar {
  height: 60px;
  float: left;
}
</style>
