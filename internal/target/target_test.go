package target

import "testing"

func TestParseHTTP(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantKind Kind
		wantHost string
		wantPort int
		wantPath string
		wantErr  bool
	}{
		{
			name:     "完整 URL",
			input:    "https://example.com/login.php",
			wantKind: KindHTTP,
			wantHost: "example.com",
			wantPort: 443,
			wantPath: "/login.php",
		},
		{
			name:     "带端口与查询串",
			input:    "http://127.0.0.1:8080/admin?a=1",
			wantKind: KindHTTP,
			wantHost: "127.0.0.1",
			wantPort: 8080,
			wantPath: "/admin",
		},
		{
			name:     "缺省 scheme 按 http 处理",
			input:    "example.com/wp-login.php",
			wantKind: KindHTTP,
			wantHost: "example.com",
			wantPort: 80,
			wantPath: "/wp-login.php",
		},
		{
			name:     "只有主机",
			input:    "http://localhost",
			wantKind: KindHTTP,
			wantHost: "localhost",
			wantPort: 80,
			wantPath: "",
		},
		{name: "空输入", input: "   ", wantErr: true},
		{name: "未知协议", input: "ftp://example.com", wantErr: true},
		{name: "非法端口", input: "http://example.com:abc/", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际得到 %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("意外报错: %v", err)
			}
			if got.Kind != tt.wantKind {
				t.Errorf("Kind = %v, 期望 %v", got.Kind, tt.wantKind)
			}
			if got.Host != tt.wantHost {
				t.Errorf("Host = %q, 期望 %q", got.Host, tt.wantHost)
			}
			if got.EffectivePort() != tt.wantPort {
				t.Errorf("Port = %d, 期望 %d", got.EffectivePort(), tt.wantPort)
			}
			if got.Path != tt.wantPath {
				t.Errorf("Path = %q, 期望 %q", got.Path, tt.wantPath)
			}
		})
	}
}

func TestParseMySQL(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantHost string
		wantPort int
		wantDB   string
		wantUser string
		wantPass string
		wantErr  bool
	}{
		{
			name:     "简化写法",
			input:    "mysql://127.0.0.1:3306",
			wantHost: "127.0.0.1",
			wantPort: 3306,
		},
		{
			name:     "只有主机默认端口",
			input:    "mysql://localhost",
			wantHost: "localhost",
			wantPort: 3306,
		},
		{
			name:     "带库名",
			input:    "mysql://db.example.com:3307/appdb",
			wantHost: "db.example.com",
			wantPort: 3307,
			wantDB:   "appdb",
		},
		{
			name:     "go-sql-driver DSN 写法",
			input:    "mysql://root:secret@tcp(192.168.1.10:3306)/app",
			wantHost: "192.168.1.10",
			wantPort: 3306,
			wantDB:   "app",
			wantUser: "root",
			wantPass: "secret",
		},
		{
			name:     "DSN 无端口",
			input:    "mysql://root:secret@tcp(10.0.0.1)/",
			wantHost: "10.0.0.1",
			wantPort: 3306,
			wantUser: "root",
			wantPass: "secret",
		},
		{name: "空输入", input: "", wantErr: true},
		{name: "缺右括号", input: "mysql://root@tcp(127.0.0.1/", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际得到 %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("意外报错: %v", err)
			}
			if got.Kind != KindMySQL {
				t.Errorf("Kind = %v, 期望 MySQL", got.Kind)
			}
			if got.Host != tt.wantHost {
				t.Errorf("Host = %q, 期望 %q", got.Host, tt.wantHost)
			}
			if got.EffectivePort() != tt.wantPort {
				t.Errorf("Port = %d, 期望 %d", got.EffectivePort(), tt.wantPort)
			}
			if got.Database != tt.wantDB {
				t.Errorf("Database = %q, 期望 %q", got.Database, tt.wantDB)
			}
			if got.User != tt.wantUser {
				t.Errorf("User = %q, 期望 %q", got.User, tt.wantUser)
			}
			if got.Password != tt.wantPass {
				t.Errorf("Password = %q, 期望 %q", got.Password, tt.wantPass)
			}
		})
	}
}

func TestResolveLiteralIP(t *testing.T) {
	tgt, err := Parse("http://127.0.0.1/login")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	ipv4, ipv6 := tgt.Resolve(0)
	if ipv4 != "127.0.0.1" {
		t.Errorf("IPv4 = %q, 期望 127.0.0.1", ipv4)
	}
	if ipv6 != "" {
		t.Errorf("IPv6 应为空，实际 %q", ipv6)
	}
}

func TestEndpoint(t *testing.T) {
	tgt, err := Parse("https://example.com:8443/admin?x=1")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	want := "https://example.com:8443/admin?x=1"
	if got := tgt.Endpoint(); got != want {
		t.Errorf("Endpoint = %q, 期望 %q", got, want)
	}
}
