// Package store 是 SQLite 持久层：项目、资源、分镜、模型配置都在这里。
//
// 只有这一层碰 SQL。上层通过 *XxxStore 上的方法拿领域对象，不自己拼查询；
// 也不在这一层做 HTTP 相关的事（错误信息给用户看的那部分留在 api 包）。
package store

import "log"

func logServerError(what string, err error) {
	log.Printf("%s: %v", what, err)
}
