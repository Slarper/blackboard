package main

import "embed"

// 前端与原型迁移种子都编译进单文件可执行程序。
// 注意：它们是在 go build 时取的快照，修改 web/ 或 seed/ 后需要重新构建。
//
//go:embed web
var webEmbed embed.FS

//go:embed seed/blackboard.seed.json
var seedEmbed []byte
