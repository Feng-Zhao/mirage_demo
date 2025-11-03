package main

import (
	"fmt"
	"log"

	"github.com/pion/webrtc/v4"
)

// SignalMessage 主消息结构
type SignalMessage struct {
	Type string `json:"type"`
	SDP  string `json:"sdp,omitempty"`
	// 使用指针，这样当它为nil时，JSON序列化会忽略它
	Candidate *webrtc.ICECandidateInit `json:"candidate,omitempty"`
	Prompt    string                   `json:"prompt,omitempty"`
}

type SignalMessageLocal struct {
	Type          string `json:"type"`
	SDP           string `json:"sdp,omitempty"`
	Candidate     string `json:"candidate,omitempty"`
	SDPMLineIndex uint16 `json:"sdpMLineIndex"`
}

// 创建 PeerConnection
func newPeerConnection() *webrtc.PeerConnection {
	config := webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{
			{
				URLs: []string{"stun:stun.l.google.com:19302"},
			},
		},
	}
	m := &webrtc.MediaEngine{}
	if err := m.RegisterDefaultCodecs(); err != nil {
		panic(err)
	}
	api := webrtc.NewAPI(webrtc.WithMediaEngine(m))
	pc, err := api.NewPeerConnection(config)
	if err != nil {
		panic(fmt.Sprintf("❌ 创建PeerConnection失败 / Failed to create PeerConnection: %v", err))
	}
	return pc
}

// 处理信令消息
func handleSignalingMessage(pc *webrtc.PeerConnection, msg SignalMessage) {
	switch msg.Type {
	case "answer":
		log.Println("📡 收到Answer / Received Answer")
		if err := pc.SetRemoteDescription(webrtc.SessionDescription{
			Type: webrtc.SDPTypeAnswer,
			SDP:  msg.SDP,
		}); err != nil {
			log.Println("❌ 设置远程描述失败 / Failed to set remote description:", err)
		} else {
			log.Println("✅ 远程描述(Answer)设置成功 / Remote description (Answer) set successfully")
		}
	case "ice-candidate":
		log.Println("📡 收到ICE Candidate / Received ICE Candidate")
		// 注意：Decart API 可能发送 null 候选者
		if msg.Candidate == nil {
			log.Println("📡 收到一个空的 (nil) ICE Candidate / Received a null ICE Candidate")
			return
		}
		if err := pc.AddICECandidate(*msg.Candidate); err != nil {
			log.Println("❌ 添加ICE候选者失败 / Failed to add ICE candidate:", err)
		}
	case "session_id":
		log.Println("ℹ️ 收到 Session ID (消息内容已在上一行日志中) / Received Session ID (content in previous log)")
	case "prompt_ack":
		log.Println("ℹ️ 收到 Prompt Acknowledgment (消息内容已在上一行日志中) / Received Prompt Acknowledgment (content in previous log)")
	default:
		log.Printf("📥 收到未知类型的信令消息 / Received unknown signaling message type: %s\n", msg.Type)
	}
}
