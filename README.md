# grid-layout-engine

`grid-layout-engine` 是一个基于方格的图布局命令行工具，支持树、有向无环图、有向环图和无向图四种布局。

## 支持的布局

| 类型 | 名称 | 场景 |
| --- | --- | --- |
| `tree` | 树 | 文件夹目录、组织架构、家谱 |
| `dag` | 有向无环图 | 课程先修关系、任务依赖、软件构建依赖 |
| `directed-cycle` | 有向环图 | 订单状态流转、交通环路、网页相互链接 |
| `undirected` | 无向图 | 好友关系、城市道路网络、设备连接关系 |

## 快速开始

### 环境要求

- Go 1.26+
- Node.js 26+

以下命令均在项目根目录执行。

### 预览布局

在浏览器中查看四种布局示例，也可以加载自己的 JSON 文件。

```sh
./dev preview
```

### 计算布局

输入包含节点和边的 JSON 文件，输出节点位置和连线路径。

```sh
go run ./cmd/grid layout < examples/tree.json
```

要将布局结果保存到文件，运行以下命令。

```sh
go run ./cmd/grid layout < examples/tree.json > layout.json
```

## 布局问题

[方格图布局问题](docs/grid-layout.md)定义了画布、节点、端口和连线等基本概念，以及所有布局共同遵循的基本约束。

在此基础上，根据图的结构和边的含义，进一步定义四类布局问题。

- [树的折叠布局问题](docs/tree-fold-layout.md)
- [有向无环图布局问题](docs/dag-layout.md)
- [有向环图布局问题](docs/directed-cycle-layout.md)
- [无向图布局问题](docs/undirected-layout.md)
