// Package id 生成短随机标识。
//
// 磁盘文件名后缀、ffmpeg 任务的临时文件名和任务 ID 都用它：这些值只需要
// 在单机内不撞车，不需要全局有序或可读，随机十六进制最省事。
package id

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"time"
)

// Hex 返回 n 字节随机数的十六进制表示（长度 2n）。
// 随机源不可用时退回纳秒时间戳：宁可理论上可能撞车，也不让「写文件」这种基础操作失败。
func Hex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b)
}
