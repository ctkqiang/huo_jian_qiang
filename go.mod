module github.com/ctkqiang/huo_jian_qiang

// 1.22 是「能用」与「好装」的交点：本仓库只用到标准库与一个纯 Go 的
// MySQL 驱动，把下限压到 1.22，Termux、各发行版与旧一点的 Go 工具链
// 都能直接 go install，CI 的 setup-go 也不会因为找不到小版本号失败。
go 1.22

require github.com/go-sql-driver/mysql v1.9.3

require filippo.io/edwards25519 v1.1.1 // indirect
