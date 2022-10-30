<script lang="ts" setup>
import {
  Menu as IconMenu,
} from "@element-plus/icons-vue";
</script>
<template>
    <el-row class="user-panel">
        <img src="../assets/avatar.jpg" class="avatar" />
        <span class='username'>云中浪子</span>
        <el-icon class="menu"><Menu /></el-icon>
    </el-row>
</template>
<style scoped>
.user-panel {
    padding-top: 10px;
    position: fixed;
    bottom: 10px;
    margin-left: -10px;
    width: 200px;
    border-top: 1px solid #bfbfc1;
}
.avatar {
  font-size: 18px;
  font-weight: bold;
  height: 42px;
  border-radius: 50%;
}
.username {
    font-size: 16px;
    font-weight: bold;
    position: relative;
    left: 10px;
    padding-top: 10px
}
.forum-title-update {
  font-size: 14px;
  color: grey;
}
.menu {
    position:absolute;
    right: 10px;
    bottom: 12px;
}
</style>
