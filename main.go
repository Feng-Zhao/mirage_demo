package main

/*
本文件源码包含一个通过 WebRTC 实现的双工收发器,链接decart.ai的mirage模型,进行试试风格渲染的示例
通过 websocket 链接到 decart.ai 的 mirage 模型, 经过 google 的公共 STUN 服务器, 双方建立连接
本地会读取 test_1280x704_25fps.h264 文件并发送,渲染结果写入 output3.h264 文件

与demo2的区别在于:
- 使用 h264 编码
*/

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/pion/webrtc/v4/pkg/media/h264reader"
	"github.com/pion/webrtc/v4/pkg/media/h264writer"
)

const (
	INPUT_FILE_NAME  = "test_1280x704_25fps.h264"
	OUTPUT_FILE_NAME = "output3.h264"
	INITIAL_PROMT    = "LEGO style"
	YOUR_API_KEY     = "xxxxx"
)

type demo3 struct{}

// setupLogging 设置日志输出到控制台和文件
func setupLogging() {
	// 尝试创建或打开日志文件
	logFilename := fmt.Sprintf("webrtc-log-%s.txt", time.Now().Format("2006-01-02_15-04-05"))
	file, err := os.OpenFile(logFilename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		log.Fatalf("无法打开日志文件 / Failed to open log file %s: %v", logFilename, err)
	}

	// 创建一个 MultiWriter，将日志同时写入文件和标准输出 (os.Stdout)
	multiWriter := io.MultiWriter(os.Stdout, file)

	// 设置 log 包的默认输出
	log.SetOutput(multiWriter)
	// 设置日志格式，包含日期、时间和微秒
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	log.Println("--- 日志系统已启动 / Logging system started ---")
}

func main() {
	setupLogging() // <-- 在 main 函数开始时设置日志
	// 创建上下文，用于控制整体程序的退出
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	d := &demo3{}
	// 启动双工收发器
	d.startDuplex(ctx, cancel)
}

// 双工收发器主函数
func (d *demo3) startDuplex(ctx context.Context, cancelFunc context.CancelFunc) {
	// 创建 peer connection
	pc := newPeerConnection()
	defer func() {
		if err := pc.Close(); err != nil {
			log.Printf("❌ 关闭PeerConnection出错 / Error closing PeerConnection: %v\n", err)
		} else {
			log.Println("✅ PeerConnection已关闭 / PeerConnection closed")
		}
	}()

	// 1. 创建一个 H264 视频轨用于发送
	videoTrack, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264},
		"video",
		"pion",
	)
	if err != nil {
		panic(err)
	}

	// 将轨道添加到 PeerConnection
	_, err = pc.AddTrack(videoTrack)
	if err != nil {
		panic(err)
	}

	// +++++++++++ Receiver 部分 +++++++++++

	// 创建 H.264 writer
	writer, err := h264writer.New(OUTPUT_FILE_NAME)
	if err != nil {
		log.Printf("❌ 创建H.264写入器出错 / Error creating H.264 writer: %v\n", err)
		return
	}
	defer func() {
		if err := writer.Close(); err != nil {
			log.Printf("❌ 关闭H.264写入器出错 / Error closing H.264 writer: %v\n", err)
		} else {
			log.Println("✅ H.264写入器已关闭 / H.264 writer closed")
		}
	}()

	// 添加轨道接收回调
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		codec := track.Codec()
		// MimeType
		log.Printf("📥📥📥 OnTrack Fired! MimeType: %s, PayloadType: %d\n", codec.MimeType, codec.PayloadType)

		if !strings.EqualFold(codec.MimeType, webrtc.MimeTypeH264) {
			log.Printf("📥 接收到不支持的轨道类型 / Received unsupported track type: %s\n", codec.MimeType)
			return
		}
		log.Println("📥 接收到远程 H.264 视频轨道，开始写入 output.h264 / Received remote H.264 video track, writing to output.h264")

		for {
			select {
			case <-ctx.Done():
				log.Println("📥 接收视频轨道已停止（上下文取消） / Video track reception stopped (context canceled)")
				return
			default:
				// 设置读取超时，以便定期检查上下文是否取消
				rtp, _, err := track.ReadRTP()
				if err != nil {
					// 检查是否是超时错误
					if _, ok := err.(net.Error); ok && err.(net.Error).Timeout() {
						continue
					}
					log.Printf("📥 读取RTP包出错 / Error reading RTP packet: %v\n", err)
					return
				}
				// 写入RTP包到IVF文件
				if err := writer.WriteRTP(rtp); err != nil {
					log.Printf("📥 写入RTP包到IVF文件出错 / Error writing RTP packet to IVF file: %v\n", err)
					return
				}
			}
		}
	})

	// +++++++++++ Receiver 部分 END +++++++++++

	// 添加ICE连接状态变化回调
	pc.OnICEConnectionStateChange(func(s webrtc.ICEConnectionState) {
		log.Printf("🔄 ICE 状态变化 / ICE State Change: %s\n", s)
		// 添加详细ICE状态日志
		switch s {
		case webrtc.ICEConnectionStateNew:
			log.Println("🔄 初始化连接... / Initializing connection...")
		case webrtc.ICEConnectionStateChecking:
			log.Println("🔍 正在检查连接路径... / Checking connection paths...")
		case webrtc.ICEConnectionStateConnected:
			log.Println("✅ 连接已建立 / Connection established")
		case webrtc.ICEConnectionStateCompleted:
			log.Println("✅ ICE协商完成 / ICE negotiation completed")
		case webrtc.ICEConnectionStateFailed:
			log.Println("❌ 连接失败 / Connection failed")
		case webrtc.ICEConnectionStateDisconnected:
			log.Println("🔌 连接已断开 / Connection disconnected")
		case webrtc.ICEConnectionStateClosed:
			log.Println("🔒 连接已关闭 / Connection closed")
		default:
			log.Println("⚠️ 未处理的ICE状态 / Unhandled ICE state:", s)
		}
	})

	// 连接到第三方的 WebSocket 服务器
	// 注意：这里使用占位符，用户需要替换为实际的wss地址
	apiKey := YOUR_API_KEY
	wsURL := fmt.Sprintf("wss://api3.decart.ai/v1/stream?api_key=%s&model=mirage", apiKey) // WebSocket地址
	// 这里不要打日志,会泄漏apikey
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		panic(fmt.Sprintf("❌ 无法连接到WebSocket服务器 / Failed to connect to WebSocket server: %v", err))
	}
	log.Println("✅ WebSocket连接已建立 / WebSocket connection established")
	defer func() {
		// 优雅关闭WebSocket连接
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "会话结束")); err != nil {
			log.Println("❌ 发送WebSocket关闭消息时出错 / Error sending WebSocket close message:", err)
		} else {
			log.Println("✅ WebSocket关闭消息已发送 / WebSocket close message sent")
		}
		// 等待一小段时间让关闭消息发送完成
		time.Sleep(100 * time.Millisecond)
		conn.Close()
		log.Println("✅ WebSocket连接已关闭 / WebSocket connection closed")
	}()

	// 添加ICE候选者收集回调
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			log.Println("🔄 ICE候选者收集完成 / ICE candidate gathering complete")
			return
		}

		candidate := c.ToJSON()
		data := SignalMessage{
			Type:      "ice-candidate", // <-- 类型必须是 "ice-candidate"
			Candidate: &candidate,      // <-- 发送完整的 Candidate 对象
		}

		conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if err := conn.WriteJSON(data); err != nil {
			log.Println("❌ 发送ICE候选者失败 / Failed to send ICE candidate:", err)
		} else {
			log.Printf("✅ 成功发送ICE候选者 / Successfully sent ICE candidate\n")
		}
	})

	// 会话结束标志
	sessionEnded := make(chan struct{})
	sessionEndedOnce := &sync.Once{}
	// 循环读取信令消息（处理answer和candidate）
	go func() {
		for {
			select {
			case <-ctx.Done():
				// 上下文取消时退出循环
				log.Println("📡 WebSocket读取goroutine退出（上下文取消） / WebSocket read goroutine exiting (context canceled)")
				return
			case <-sessionEnded:
				// 会话结束时退出循环
				log.Println("📡 WebSocket读取goroutine退出（会话结束） / WebSocket read goroutine exiting (session ended)")
				return
			default:
				// 设置读取超时，以便定期检查上下文是否取消
				conn.SetReadDeadline(time.Now().Add(10 * time.Second))
				var msg SignalMessage
				if err := conn.ReadJSON(&msg); err != nil {
					// 检查是否是超时错误，如果是，继续循环
					if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
						continue
					}
					// 检查是否是关闭错误
					if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
						log.Println("📡 WebSocket连接已被对方关闭 / WebSocket connection closed by peer")
						sessionEndedOnce.Do(func() { close(sessionEnded) }) // <-- (2) 修复Panic: 使用 Once 关闭
						return
					}
					// 检查是否是连接失败错误（如"repeated read on failed websocket connection"）
					if websocket.IsUnexpectedCloseError(err) || strings.Contains(err.Error(), "use of closed network connection") {
						log.Println("📡 WebSocket连接已失败，无法继续读取 / WebSocket connection failed, cannot read")
						sessionEndedOnce.Do(func() { close(sessionEnded) }) // <-- (2) 修复Panic: 使用 Once 关闭
						return
					}
					log.Println("📡 WebSocket读取错误 / WebSocket read error:", err)
					continue
				}
				log.Printf("📡 收到WebSocket消息 / Received WebSocket message: %+v\n", msg)
				handleSignalingMessage(pc, msg)
			}
		}
	}()

	// 创建并发送Offer
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		panic(fmt.Sprintf("❌ 创建Offer失败 / Failed to create Offer: %v", err))
	}
	if err := pc.SetLocalDescription(offer); err != nil {
		panic(fmt.Sprintf("❌ 设置本地描述失败 / Failed to set local description: %v", err))
	}

	log.Println("📤 发送Offer / Sending Offer")
	offerMsg := SignalMessage{
		Type: "offer",
		SDP:  offer.SDP,
	}
	conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if err := conn.WriteJSON(offerMsg); err != nil {
		panic(fmt.Sprintf("❌ 发送Offer失败 / Failed to send Offer: %v", err))
	}

	// 等待ICE连接建立后再发送视频帧
	iceConnected := make(chan struct{})
	iceConnectedOnce := &sync.Once{}
	pc.OnICEConnectionStateChange(func(s webrtc.ICEConnectionState) {
		log.Printf("🔄 ICE 状态变化 / ICE State Change: %s\n", s) // <-- 已从 fmt.Printf 改为 log.Printf
		switch s {
		case webrtc.ICEConnectionStateConnected:
			log.Println("✅ 连接已建立 / Connection established") // <-- 已从 fmt.Println 改为 log.Println
			iceConnectedOnce.Do(func() {
				close(iceConnected)
			})
		}
	})

	// 等待ICE连接建立（最多等待10秒）
	select {
	case <-iceConnected:
		// 发送风格提示 (Prompt)
		promptMsg := SignalMessage{
			Type:   "prompt",
			Prompt: INITIAL_PROMT, // 在这里定义你想要的风格
		}
		log.Printf("🎨 发送风格提示 / Sending style prompt: '%s'\n", promptMsg.Prompt)
		if err := conn.WriteJSON(promptMsg); err != nil {
			log.Println("❌ 发送Prompt失败 / Failed to send Prompt:", err)
			return
		}

		// ICE连接成功，开始发送视频帧
		log.Println("✅ ICE连接建立成功，开始发送视频帧... / ICE connection established, starting to send video frames...")

		// 打开h264视频文件
		file, err := os.Open(INPUT_FILE_NAME) // 本地输入视频文件
		if err != nil {
			panic(fmt.Sprintf("❌ 无法打开视频文件 / Failed to open video file: %v", err))
		}

		// **重要**: H.264 文件没有帧率头信息，必须手动指定
		const fps = 25
		frameDuration := time.Second / fps
		log.Printf("📽️ 视频信息: 帧率=%d / Video info: FPS=%d\n",
			fps,
			fps,
		)

		// 创建一个通道，用于从文件读取器向 Ticker 发送完整的帧
		frameChannel := make(chan []byte, 5) // 缓冲5帧

		// 启动一个 goroutine 来读取文件、组装帧并将其放入通道
		go readH264File(ctx, file, frameChannel)

		ticker := time.NewTicker(frameDuration) // 根据视频帧率设置发送间隔
		defer ticker.Stop()

		frameCount := 0
		videoComplete := false
		for {
			select {
			case <-ctx.Done():
				log.Println("📤 视频发送被取消（上下文取消） / Video sending canceled (context canceled)")
				return
			case <-ticker.C:
				frameData, ok := <-frameChannel
				if !ok {
					// 通道已关闭，意味着文件已读取完毕
					log.Println("✅ H.264 码流发送完成 / H.264 stream sending complete")
					videoComplete = true
					break
				}
				sample := media.Sample{Data: frameData, Duration: frameDuration}
				if err := videoTrack.WriteSample(sample); err != nil {
					// 检查是否是 "write on closed track" 错误
					if strings.Contains(err.Error(), "write on closed track") ||
						strings.Contains(err.Error(), "use of closed network connection") {
						log.Println("📤 尝试在已关闭的轨道上写入，停止发送 / Attempted to write on a closed track, stopping sending")
						return
					}
					log.Println("❌ WriteSample err:", err)
					return
				} else {
					frameCount++
					if frameCount%100 == 0 {
						log.Printf("📤 已发送 %d 帧 / Sent %d frames\n", frameCount)
					}
				}
			}
			if videoComplete {
				break
			}
		}

		// 视频发送完成后，优雅退出
		if videoComplete {
			log.Println("📤 开始退出流程... / Starting graceful exit...")

			// 等待一小段时间让消息发送完成
			time.Sleep(500 * time.Millisecond)

			// 通知所有goroutine退出
			cancelFunc()
			sessionEndedOnce.Do(func() { close(sessionEnded) }) // <-- (3) 修复Panic: 使用 Once 关闭

			// 等待所有操作完成
			time.Sleep(1 * time.Second)

			log.Println("✅ 程序已退出 / Program exited gracefully")
		}
	case <-time.After(30 * time.Second):
		panic("❌ ICE连接超时（30秒） / ICE connection timed out (30 seconds)")
	}
}

// readH264File 从 H.264 文件中读取 NALU，
// 将它们组装成完整的帧，并通过通道发送。
// *** (已修改) ***
// 新逻辑：此函数现在不依赖 AUD (Nal Unit Type 9)。
// 它会缓冲 SPS(7), PPS(8), SEI(6) 等 NALU，
// 当遇到
//
//	Slice (1) 或 IDR Slice (5) NALU 时，
//
// 它会将该 NALU 也添加到缓冲区，
//
//	然后将整个缓冲区（[SPS, PPS, ..., Slice]）
//
// 作为一个单独的帧发送。
func readH264File(ctx context.Context, file *os.File, frameChannel chan<- []byte) {
	// 确保在此 goroutine 退出时关闭文件和通道
	defer file.Close()
	defer close(frameChannel)

	// 创建H.264文件读取器
	h264, err := h264reader.NewReader(file) // <-- 你的代码使用的是 NewReader, 保持不变
	if err != nil {
		log.Printf("❌ 无法创建H.264读取器 / Failed to create H.264 reader: %v\n", err)
		return
	}

	// naluBuffer 用于缓存构成单帧的所有 NALU
	naluBuffer := new(bytes.Buffer)

	for {
		// 检查上下文是否已被取消
		select {
		case <-ctx.Done():
			log.Println("📤 H.264 文件读取 goroutine 已取消 / H.264 file reading goroutine canceled")
			return
		default:
			// 继续执行
		}

		// 读取下一个 NALU
		nal, err := h264.NextNAL()
		if err != nil {
			if err == io.EOF {
				// 到达文件末尾
				// 发送缓冲区中剩余的最后一帧 (如果有)
				// 这通常是最后的 SPS/PPS，如果没有跟 Slice 的话
				if naluBuffer.Len() > 0 {
					select {
					case frameChannel <- naluBuffer.Bytes():
					case <-ctx.Done():
					}
				}
				log.Println("📤 H.264 文件读取完成 (EOF) / H.264 file reading complete (EOF)")
				return
			}
			log.Printf("❌ 读取 H.264 NALU 失败 / Failed to read H.264 NALU: %v\n", err)
			return
		}

		// 检查 NALU 类型。 0x1F 是 NALU 类型的掩码。
		nalType := nal.UnitType

		// 将当前 NALU 写入缓冲区
		_, err = naluBuffer.Write(nal.Data)
		if err != nil {
			log.Printf("❌ 写入 NALU 到缓冲区失败 / Failed to write NALU to buffer: %v\n", err)
			return
		}

		// 检查 NALU 是否是图像数据 (Slice 或 IDR Slice)
		isSlice := nalType == h264reader.NalUnitTypeCodedSliceNonIdr || nalType == h264reader.NalUnitTypeCodedSliceIdr

		if isSlice {
			// 这是图像数据。缓冲区现在包含 [SPS, PPS, ..., SliceData]
			// 将整个缓冲区作为一帧发送
			select {
			case frameChannel <- naluBuffer.Bytes():
			case <-ctx.Done():
				log.Println("📤 发送帧时上下文已取消 / Context canceled while sending frame")
				return
			}
			naluBuffer.Reset() // 重置缓冲区，为下一帧做准备
		}
		// 如果不是 Slice (例如 SPS, PPS, SEI, AUD)，
		// 我们不做任何操作，只是让它们留在缓冲区里，
		// 等待下一个 Slice NALU 到来时一起发送。
	}
}
