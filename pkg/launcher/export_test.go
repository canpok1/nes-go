package launcher

import "time"

// SetRemoteNow は、Remote が「AI 操作中」かを決める時刻の取り方を差し替える（テスト用）
func SetRemoteNow(r *Remote, now func() time.Time) {
	r.now = now
}
