//go:build windows

package main

// manifest 使用資源 ID 1，rsrc 接續將第一組圖示配置為 ID 2。
//
//go:generate rsrc -manifest ezpub.exe.manifest -ico ../../assets/ezpub.ico -arch amd64 -o rsrc.syso
const applicationIconResourceID = 2
