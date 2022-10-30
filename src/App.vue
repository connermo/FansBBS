<script setup>
// This starter template is using Vue 3 <script setup> SFCs
// Check out https://vuejs.org/api/sfc-script-setup.html#script-setup
import "./assets/base.css"
import ForumList from "./components/ForumList.vue"
import PostList from "./components/PostList.vue"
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
  width: 400px;
  height: 100%;
}
.article {
  width: 100%;
}
</style>
