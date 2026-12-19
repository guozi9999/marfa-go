// 本文件处理地图门的开启、自动关闭和状态广播。
package main

import (
	"time"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// ProcessDoors 关闭超过开启时限的地图门组。
func ProcessDoors(envir *Environment, currentTick int64, cfg *ServerConfig, server *netserver.TCPServer) {
	for i := range envir.Doors {
		door := &envir.Doors[i]
		if door.State == 1 && currentTick-door.OpenTick > cfg.GetDoorCloseDelay() {
			door.State = 0
			log.Logf(log.LevelDebug, "Doors", "door %d auto-closed at (%d,%d)", door.ID, door.X, door.Y)
			if envir.rawMap != nil {
				envir.rawMap.CloseDoor(door.X, door.Y)
			}
			// 通知周围玩家关门，否则客户端以为门仍开着，
			// 走向门口会被服务端拒绝并回拉冻结（SMMoveFail）。
			broadcastDoorStatus(envir, server, protocol.SMCloseDoor, door.X, door.Y)
		}
	}
}

// broadcastDoorStatus 向门坐标 ±12 格内所有玩家广播门开关消息。
// Delphi: SendDoorStatus 广播 RM_DOOROPEN/RM_DOORCLOSE（UsrEngn.pas:2645-2682），
// 各玩家转发 SM_OPENDOOR_OK/SM_CLOSEDOOR（ObjBase.pas:5747-5764）。
func broadcastDoorStatus(envir *Environment, server *netserver.TCPServer, smIdent uint16, doorX, doorY int) {
	if envir == nil {
		return
	}
	resp := protocol.MakeDefaultMsg(smIdent, 0, uint16(doorX), uint16(doorY), 0)
	x0, x1 := doorX-12, doorX+12
	y0, y1 := doorY-12, doorY+12
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= envir.Width {
		x1 = envir.Width - 1
	}
	if y1 >= envir.Height {
		y1 = envir.Height - 1
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			cell := &envir.Cells[y*envir.Width+x]
			for i := range cell.ObjList {
				o := &cell.ObjList[i]
				if o.Type != OS_MOVINGOBJECT {
					continue
				}
				p, ok := o.Obj.(*PlayObject)
				if !ok || p.Ghost || p.Session == nil {
					continue
				}
				server.Send(p.Session.ID, resp, "")
			}
		}
	}
}

// HandleOpenDoor 打开玩家请求的相邻门组，使两端的通行状态一致。
func (p *PlayObject) HandleOpenDoor(msg SendMessage, server *netserver.TCPServer) {
	if p.envir == nil {
		return
	}
	x, y := msg.Param2, msg.Param3
	if abs(x-p.CurrX) <= 1 && abs(y-p.CurrY) <= 1 {
		for i := range p.envir.Doors {
			door := &p.envir.Doors[i]
			if door.X != x || door.Y != y || int(door.ID) != msg.Param1 {
				continue
			}
			if p.envir.rawMap == nil || !p.envir.rawMap.IsDoorOpen(x, y) {
				door.State = 1
				door.OpenTick = time.Now().UnixMilli()
				if p.envir.rawMap != nil {
					p.envir.rawMap.OpenDoor(x, y)
				}
			}
			broadcastDoorStatus(p.envir, server, protocol.SMOpenDoorOK, x, y)
			return
		}
	}
	resp := protocol.MakeDefaultMsg(protocol.SMOpenDoorLock, 0, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}
