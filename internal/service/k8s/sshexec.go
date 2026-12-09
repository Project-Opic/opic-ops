// Package k8s —— SSH 通道：端口探测、密码登录校验、单命令执行。
//
// 参照：k8smanager@1b6a1d82 backend/ops/services/system_tools.py:231-307（检测文案逐字沿用）。
// 与上游的差别：paramiko → golang.org/x/crypto/ssh（同一协议，原生实现）。
// 主机密钥策略：上游按 settings 的 AutoAdd 口径放行，这里等价为「首次即信任」
// （已知差异 P06，见 04-k8s-parity.md；生产环境应改为 known_hosts 强校验）。
package k8s

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// SSHProbe 是一次连通性检测的结论。
type SSHProbe struct {
	Success bool
	Detail  string
	Mode    string // ssh_password / port_only / decrypt_failed
}

const sshProbeTimeout = 5 * time.Second

// tcpPortProbe 只测端口是否可建连，不校验证书与凭据（对齐上游 run_telnet）。
func tcpPortProbe(host string, port int64) (bool, string) {
	address := net.JoinHostPort(strings.TrimSpace(host), strconv.FormatInt(port, 10))
	conn, err := net.DialTimeout("tcp", address, sshProbeTimeout)
	if err != nil {
		return false, "无法连接目标 SSH 端口，请检查网络和防火墙策略"
	}
	_ = conn.Close()
	return true, "SSH 端口可连通（未托管 SSH 密码，本次只检测端口）"
}

// sshKeyPath 返回优先读取的 SSH 私钥路径：环境变量 KUBEASZ_SSH_KEY_PATH > /root/.ssh/id_rsa。
// 空值表示不启用密钥认证。
func sshKeyPath() string {
	if p := strings.TrimSpace(os.Getenv("KUBEASZ_SSH_KEY_PATH")); p != "" {
		return p
	}
	return "/root/.ssh/id_rsa"
}

// sshSigner 加载默认私钥；文件不存在或解析失败返回 nil（不报错，留给密码认证兜底）。
func sshSigner() ssh.Signer {
	p := sshKeyPath()
	if p == "" {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	signer, err := ssh.ParsePrivateKey(b)
	if err != nil {
		return nil
	}
	return signer
}

// sshAuthMethods 按「密码优先、密钥兜底」的方式组装认证方法；密码为空时若私钥存在则使用密钥。
func sshAuthMethods(password string) []ssh.AuthMethod {
	methods := []ssh.AuthMethod{}
	if strings.TrimSpace(password) != "" {
		methods = append(methods, ssh.Password(password))
	}
	if signer := sshSigner(); signer != nil {
		methods = append(methods, ssh.PublicKeys(signer))
	}
	return methods
}

// sshPasswordProbe 用密码或私钥认证建连，验证登记的凭据是否真实有效。
// 返回的 Detail 逐字沿用上游四类失败文案，便于与参照实例并排比对。
func sshPasswordProbe(host string, port int64, user, password string) SSHProbe {
	user = strings.TrimSpace(user)
	if user == "" {
		return SSHProbe{Detail: "请填写登录用户名", Mode: "ssh_password"}
	}
	methods := sshAuthMethods(password)
	if len(methods) == 0 {
		return SSHProbe{Detail: "该机器未托管 SSH 密码且未找到默认私钥，无法进行登录校验", Mode: "ssh_password"}
	}
	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            methods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 见文件头 P06
		Timeout:         sshProbeTimeout,
	}
	address := net.JoinHostPort(strings.TrimSpace(host), strconv.FormatInt(port, 10))
	client, err := ssh.Dial("tcp", address, cfg)
	if err != nil {
		return SSHProbe{Detail: classifySSHError(err), Mode: "ssh_password"}
	}
	_ = client.Close()
	mode := "ssh_password"
	if strings.TrimSpace(password) == "" {
		mode = "ssh_key"
	}
	return SSHProbe{Success: true, Detail: "SSH 登录成功，凭据有效", Mode: mode}
}

// classifySSHError 把 x/crypto/ssh 的错误归类成上游的四类中文说明。
func classifySSHError(err error) string {
	if err == nil {
		return ""
	}
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "unable to authenticate"), strings.Contains(text, "no supported methods"):
		return "SSH 登录被拒绝：用户名或密码不正确"
	case strings.Contains(text, "handshake failed"), strings.Contains(text, "ssh:"):
		return "SSH 协议协商失败：目标端口可能不是 SSH 服务"
	case strings.Contains(text, "connection refused"), strings.Contains(text, "no route to host"),
		strings.Contains(text, "i/o timeout"), strings.Contains(text, "connection timed out"),
		strings.Contains(text, "network is unreachable"), strings.Contains(text, "connection reset"):
		return "无法连接目标 SSH 端口，请检查网络和防火墙策略"
	default:
		return fmt.Sprintf("检测失败：%v", err)
	}
}

// sshRunCommand 用密码或私钥登录执行一条命令，返回合并后的 stdout。
// 单命令超时由 ctx 控制：水位采集命令内含 sleep 1，故给 12 秒（对齐上游 COMMAND_TIMEOUT）。
func sshRunCommand(host string, port int64, user, password, command string, timeout time.Duration) (string, error) {
	methods := sshAuthMethods(password)
	if len(methods) == 0 {
		return "", errors.New("未配置 SSH 密码或默认私钥")
	}
	cfg := &ssh.ClientConfig{
		User:            strings.TrimSpace(user),
		Auth:            methods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         8 * time.Second, // 对齐上游 CONNECT_TIMEOUT
	}
	address := net.JoinHostPort(strings.TrimSpace(host), strconv.FormatInt(port, 10))
	client, err := ssh.Dial("tcp", address, cfg)
	if err != nil {
		return "", err
	}
	defer func() { _ = client.Close() }()

	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer func() { _ = session.Close() }()

	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()

	select {
	case err := <-done:
		if err != nil {
			message := strings.TrimSpace(stderr.String())
			if message == "" {
				message = err.Error()
			}
			return stdout.String(), errors.New(message)
		}
		return stdout.String(), nil
	case <-time.After(timeout):
		_ = session.Signal(ssh.SIGKILL)
		return stdout.String(), fmt.Errorf("命令执行超时（%s）", timeout)
	}
}

// SSHCredentialsForMachine 供终端模块使用：统一从这里取连接信息与解密后的密码，
// 避免终端层直接触碰密文列（C001：明文密码绝不落库、绝不进日志）。
func SSHCredentialsForMachine(id int64) (string, int64, string, string, error) {
	m, err := machineDB.GetMachine(id)
	if err != nil {
		return "", 0, "", "", err
	}
	if m == nil {
		return "", 0, "", "", errors.New("机器不存在")
	}
	return m.IPAddress, m.SSHPort, m.SSHUser, cipherForRead().Decrypt(m.EncryptedPassword), nil
}

// PodExecTarget 为 Pod 终端挑选一台承载该集群的节点：优先 master，其次任意已分配机器。
// 终端命令在该节点上通过 kubectl exec 执行（见 04-k8s-parity.md P07：
// Kubernetes exec 原生协议是 SPDY，当前环境无可用 SPDY 客户端，故走节点 kubectl 通道）。
func PodExecTarget(clusterID int64) (string, int64, string, string, error) {
	// clusterID 来自已解析的 int64，直接内联避免 GORM Raw 在带 ::jsonb 转换的
	// SQL 上误判占位符（此前报 "expected 1 arguments, got 0"）。
	row, err := ops.One(fmt.Sprintf(`SELECT m.ip_address, m.ssh_port, m.ssh_user, m.encrypted_password
		FROM biz_k8s_machine m
		JOIN biz_k8s_cluster c ON c.slug = m.cluster_name AND c.id = %d
		ORDER BY CASE WHEN m.roles @> '["master"]'::jsonb THEN 0 ELSE 1 END, m.id LIMIT 1`, clusterID))
	if err != nil {
		return "", 0, "", "", err
	}
	if row == nil {
		return "", 0, "", "", errors.New("该集群尚未绑定机器台账节点，无法打开 Pod 终端")
	}
	host, port, user := strOf(row["ip_address"]), intOf(row["ssh_port"]), strOf(row["ssh_user"])
	password := cipherForRead().Decrypt(strOf(row["encrypted_password"]))
	if password == "" && sshSigner() == nil {
		return "", 0, "", "", errors.New("集群节点未托管 SSH 密码且未配置私钥，无法打开 Pod 终端")
	}
	return host, port, user, password, nil
}
