<script lang="ts" setup></script>
<template>
  <el-row class="action-group" type="flex" align="middle">
      <img src="../assets/thumb-up.svg" class="icon" />
      <span class="icon-text">1233</span>
      <img src="../assets/star.svg" class="icon" />
      <span class="icon-text">收藏</span>
      <img src="../assets/share.svg" class="icon" />
      <span class="icon-text">分享</span>
  </el-row>
</template>
<style scoped>
.action-group {
  height: 48px;
  padding-top: 10px;
  padding-bottom: 10px;
}
.icon {
  height: 16px;
  width: 16px;
}
.icon-text {
  font-size: 14px;
  color: grey;
  padding-left: 5px;
  padding-right: 30px;
  font-weight: 400;
}
</style>