<script lang="ts" setup>
import {
  Document,
  Menu as IconMenu,
  Location,
  Setting,
} from "@element-plus/icons-vue";
import LoginComp from "./LoginComp.vue"
const handleOpen = (key: string, keyPath: string[]) => {
  console.log(key, keyPath);
};
const handleClose = (key: string, keyPath: string[]) => {
  console.log(key, keyPath);
};
</script>

<template>
  <el-col class="side-bar">
    <el-row class="logo-top">
      <img src="../assets/logo.png" class="logo" />
      <span class='logo-text'>LinuxFans</span>
    </el-row>
    <el-menu
      default-active="1"
      active-text-color="#000000"
      class="forums"
      @open="handleOpen"
      @close="handleClose"
    >
      <el-menu-item index="1">
        <el-icon><Menu /></el-icon>
        <div>所有帖子</div>
        <div id="unread">2156</div>
      </el-menu-item>
      <el-menu-item index="2">
        <el-icon><star /></el-icon>
        <span>内核技术</span>
      </el-menu-item>
      <el-menu-item index="3">
        <el-icon><Document /></el-icon>
        <span>桌面技术</span>
      </el-menu-item>
      <el-menu-item index="4">
        <el-icon><Location /></el-icon>
        <span>前端技术</span>
      </el-menu-item>
    </el-menu>
    <LoginComp />
  </el-col>
</template>

<style scoped>
.logo-top {
  background-color: #dfdfdf;
  top: 0px;
  padding-top: 25px;
  padding-bottom: 20px;
  margin-left: -10px;
  height: 100px;
  position: fixed;
  z-index: 999;
  min-width: 200px;
}
.side-bar {
  background-color: #dfdfdf;
  padding-left: 20px;
  height: 100%;
  padding-top: 100px;
}
.logo {
  height: 64px;
  width: 64px;
}
.logo-text {
  font-size: 26px;
  margin-top: 15px;
  font-weight: bold;
}
.forums {
  min-width: 220px;
  background-color: #dfdfdf;
  padding: 10px;
  font-weight: bold;
}
.el-menu {
  height: 100%;
  position: fixed;
  left: 0px;
}

.el-menu-item {
  height: 40px;
  border-radius: 5px;
}

.el-menu-item.is-active {
  background-color: #bfbfc1;
}
.el-menu-item:hover {
  background-color: #efefef;
  z-index: 1000;
}
#unread {
  color: grey;
  position: absolute;
  right: 10px;
}
</style>
