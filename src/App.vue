<script setup>
// This starter template is using Vue 3 <script setup> SFCs
// Check out https://vuejs.org/api/sfc-script-setup.html#script-setup
import "./assets/base.css";

import ForumList from "./components/ForumList.vue";
import PostList from "./components/PostList.vue";
import Article from "./components/Article.vue";
import Actions from "./components/Actions.vue";
import Comments from "./components/Comments.vue";
</script>

<template>
  <el-container>
    <el-aside width="220px">
      <ForumList />
    </el-aside>
    <div class="post-list">
      <PostList />
    </div>
    <el-main class="article">
      <Article />
      <Actions />
      <Comments />
    </el-main>
  </el-container>
</template>

<style>
#app {
  font-family: Avenir, Helvetica, Arial, sans-serif;
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
  text-align: left;
  margin-top: 0px;
}
.post-list {
  width: 350px;
  height: 100%;
}
.article {
  width: 50%;
  min-width: 500px;
}
</style>
