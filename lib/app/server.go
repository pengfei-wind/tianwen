package app

import (
	"errors"
	"log"
	"net"
	"net/http"
	"time"
	"tw_wind/lib/user"
)

// StartCommunication 在默认端口启动 HTTP 与 TCP 服务
func StartCommunication() {
	if _, _, err := StartCommunicationServers(":5911", ":5912"); err != nil {
		log.Printf("[server] 服务启动失败: %v", err)
	}
}

// StartCommunicationServers 监听指定 HTTP 与 TCP 地址并启动服务
func StartCommunicationServers(httpAddr, tcpAddr string) (*http.Server, net.Listener, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", user.HandleLogin)
	mux.HandleFunc("/signup", user.HandleSignup)
	mux.HandleFunc("/register", user.HandleSignup)

	httpSrv := &http.Server{
		Addr:              httpAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	httpLn, err := net.Listen("tcp", httpAddr)
	if err != nil {
		return nil, nil, err
	}

	tcpLn, err := net.Listen("tcp", tcpAddr)
	if err != nil {
		_ = httpLn.Close()
		return nil, nil, err
	}

	log.Printf("[http %s] 已启动", httpAddr)
	go func() {
		if err := httpSrv.Serve(httpLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[http %s] 异常退出: %v", httpAddr, err)
		}
	}()

	log.Printf("[tcp %s] 已启动", tcpAddr)
	go func() {
		for {
			conn, err := tcpLn.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				log.Printf("[tcp %s] accept 失败: %v", tcpAddr, err)
				continue
			}
			go handleTCPConn(conn)
		}
	}()

	return httpSrv, tcpLn, nil
}

func handleTCPConn(conn net.Conn) {
	HandleGameConnection(conn)
}
