<script lang="ts" setup>
import { Search, Edit } from "@element-plus/icons-vue";
import PostListItem from "./PostListItem.vue"
</script>
<template>
  <div class="post-list">
    <div class="top-bar">
      <el-input class="search-bar" placeholder="搜索" :prefix-icon="Search" />
      <el-icon class="edit-icon" size="24px"><Edit /></el-icon>
    </div>
    <el-scrollbar>
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
      <PostListItem />
      <hr />
    </el-scrollbar>
  </div>
</template>

<style scoped>
.post-list {
  padding: 0px;
  border-right: 1px solid #dfdfdf;
  height: 100%;
  position: fixed;
}
.edit-icon {
  float: right;
  height: 32px;
}
.top-bar {
  vertical-align: bottom;
  padding: 10px;
  border-bottom: 1px solid #dfdfdf;
}
.search-bar {
  width: 70%;
}
hr {
  border: none;
  height: 1px;
  color: #dfdfdf;
  background-color: #dfdfdf;
  margin: 0px 10px;
}

</style>
