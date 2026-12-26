// 本文件验证好友窗口通过键盘和鼠标处理长名单。
package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
)

// TestFriendPanelClicks 验证打开、翻页、选中、发送删除和刷新后回到有效页。
func TestFriendPanelClicks(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	h := &NetHandler{playScene: s}
	var lines []string
	for i := 0; i <= friendRows; i++ {
		lines = append(lines, fmt.Sprintf("好友%d/1", i))
	}
	var queries int
	var deleted string
	s.sendQueryFriends = func() { queries++ }
	s.sendDelFriend = func(name string) { deleted = name }
	s.OnKey(86, 1)
	if !s.hudFriend.Visible || queries != 1 {
		t.Fatal("V 未打开好友窗口并请求列表")
	}
	h.parseFriendList(strings.Join(lines, "\n"))
	click := func(x, y int) {
		t.Helper()
		x, y = s.hudFriend.AbsX()+x, s.hudFriend.AbsY()+y
		if !s.ui.RouteMouseDown(x, y, 0) || !s.ui.RouteMouseUp(x, y, 0) {
			t.Fatalf("好友窗口未处理点击 (%d,%d)", x, y)
		}
	}
	click(95, 315)
	if deleted != "" {
		t.Fatal("未选择时发送了删除")
	}
	click(257, 315)
	click(26, friendListY+4)
	click(95, 315)
	if s.friendPage != 1 || deleted != fmt.Sprintf("好友%d", friendRows) {
		t.Fatalf("第二页删除目标错误，页=%d，目标=%q", s.friendPage, deleted)
	}
	h.parseFriendList(strings.Join(lines[:friendRows], "\n"))
	if s.friendPage != 0 || s.friendSelected != "" {
		t.Fatal("末页成员被删除后未重置页码和选中项")
	}
	click(276, 20)
	if s.hudFriend.Visible || s.State.ShowFriend {
		t.Fatal("点击红叉未关闭好友窗口")
	}
}
