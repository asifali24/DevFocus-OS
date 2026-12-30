package topics

// BuiltinTopic defines a built-in programming or CS topic pack.
type BuiltinTopic struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	ShortName   string   `json:"shortName"`
	Description string   `json:"description"`
	Keywords    []string `json:"keywords"`
}

// CustomTopic is a user-defined learning topic.
type CustomTopic struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
}

// TrustedChannel is a whitelisted YouTube channel whose videos always show.
type TrustedChannel struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

// FilterSettings controls topic matching and YouTube UI behavior.
type FilterSettings struct {
	DisabledBuiltinTopics []string         `json:"disabledBuiltinTopics"`
	CustomTopics          []CustomTopic    `json:"customTopics"`
	TrustedChannels       []TrustedChannel `json:"trustedChannels"`
	HideShorts            bool             `json:"hideShorts"`
	HideEndscreen         bool             `json:"hideEndscreen"`
	HideComments          bool             `json:"hideComments"`
	ShowStatusPill        bool             `json:"showStatusPill"`
	ExcludeGamingNoise    bool             `json:"excludeGamingNoise"`
	BlockAds              bool             `json:"blockAds"`
}

// DefaultFilterSettings returns the default DevFocus filtering rules.
func DefaultFilterSettings() FilterSettings {
	return FilterSettings{
		DisabledBuiltinTopics: []string{},
		CustomTopics:          []CustomTopic{},
		TrustedChannels:       []TrustedChannel{},
		HideShorts:            true,
		HideEndscreen:         true,
		HideComments:          false,
		ShowStatusPill:        true,
		ExcludeGamingNoise:    true,
		BlockAds:              true,
	}
}

// NoiseExclusionKeywords blocks common non-dev collisions like "Minecraft Java Edition" or "Taylor Swift".
// Custom topics explicitly added by the user always override these exclusions.
var NoiseExclusionKeywords = []string{
	"minecraft",
	"taylor swift",
	"swifties",
	"java coffee",
	"javanese",
	"rust raid",
	"rust wipe",
	"rust pvp",
	"rust movie",
	"gta 5",
	"gta v",
	"valorant",
	"fortnite",
	"bgmi",
	"pubg",
	"free fire",
	"roblox",
	"mukbang",
	"prank video",
	"fashion haul",
}

// BuiltinTopics mirrors all 15 programming & CS topic packs from youtube-dev-focus.
var BuiltinTopics = []BuiltinTopic{
	{
		ID:          "java",
		Name:        "Java & JVM",
		ShortName:   "Java",
		Description: "Core Java, JVM internals, Maven/Gradle, Hibernate, JPA, Kotlin, concurrency",
		Keywords: []string{
			"java", "jvm", "jdk", "jre", "java 8", "java 11", "java 17", "java 21", "java 25",
			"core java", "advanced java", "java streams", "stream api", "collections framework",
			"java concurrency", "multithreading", "virtual threads", "project loom",
			"garbage collection", "garbage collector", "jvm internals", "bytecode",
			"apache maven", "maven build", "maven tutorial", "maven dependency", "pom.xml",
			"gradle", "hibernate orm", "hibernate jpa", "hibernate tutorial", "hibernate java",
			"spring hibernate", "jpa", "jdbc", "jakarta ee", "servlet", "jsp",
			"junit", "mockito", "kotlin", "scala", "groovy", "quarkus", "micronaut",
		},
	},
	{
		ID:          "springboot",
		Name:        "Spring & Spring Boot",
		ShortName:   "Spring Boot",
		Description: "Spring Boot, Spring Security, Spring Cloud, WebFlux, Data JPA, DI/IoC",
		Keywords: []string{
			"spring boot", "springboot", "spring framework", "spring mvc", "spring security",
			"spring cloud", "spring data", "spring data jpa", "spring webflux", "spring batch",
			"spring ai", "spring core", "spring io", "spring integration", "spring actuator",
			"dependency injection", "inversion of control", "resttemplate", "webclient",
			"openfeign", "eureka server", "spring reactive",
		},
	},
	{
		ID:          "dsa",
		Name:        "DSA & Algorithms",
		ShortName:   "DSA",
		Description: "Data structures, algorithms, LeetCode, DP, graphs, trees, competitive coding",
		Keywords: []string{
			"dsa", "data structures", "data structure", "algorithms", "algorithm",
			"leetcode", "codeforces", "codechef", "hackerrank", "neetcode", "striver",
			"take u forward", "competitive programming", "dynamic programming",
			"binary tree", "binary search", "binary search tree", "bst", "linked list",
			"graph algorithm", "graph theory", "dijkstra", "bellman ford", "floyd warshall",
			"kruskal", "prim algorithm", "bfs", "dfs", "trie", "segment tree", "fenwick tree",
			"binary heap", "min heap", "max heap", "priority queue", "sliding window",
			"two pointers", "monotonic stack", "backtracking", "recursion", "memoization",
			"time complexity", "space complexity", "big o", "sorting algorithm",
			"quicksort", "mergesort", "merge sort", "quick sort", "hashmap", "hash map",
			"hash table", "red black tree", "avl tree", "union find", "disjoint set",
			"topological sort", "greedy algorithm", "bit manipulation", "kmp algorithm", "lru cache",
		},
	},
	{
		ID:          "networking",
		Name:        "Computer Networking",
		ShortName:   "Networking",
		Description: "TCP/IP, HTTP/2/3, DNS, BGP, TLS/SSL, gRPC, WebSockets, proxies, OSI model",
		Keywords: []string{
			"networking", "computer networks", "computer networking", "tcp/ip", "tcp", "udp",
			"http", "https", "http/2", "http/3", "http2", "http3", "quic", "dns", "bgp",
			"osi model", "subnetting", "cidr", "ip address", "ipv4", "ipv6", "tls", "ssl", "mtls",
			"websocket", "websockets", "webrtc", "grpc", "protobuf", "protocol buffers",
			"load balancer", "load balancing", "reverse proxy", "forward proxy",
			"nginx", "haproxy", "envoy proxy", "cdn", "wireshark", "socket programming",
			"network sockets", "tcp socket", "network address translation", "nat traversal",
			"arp protocol", "dhcp", "vlan", "routing protocol", "packet switching",
			"network security", "ccna",
		},
	},
	{
		ID:          "hld",
		Name:        "High-Level Design (HLD)",
		ShortName:   "HLD / System Design",
		Description: "System design, distributed systems, microservices, Kafka, Redis, scaling",
		Keywords: []string{
			"hld", "high level design", "high-level design", "system design", "systems design",
			"distributed systems", "distributed system", "microservices", "microservice",
			"monolithic architecture", "monolith vs microservices", "modular monolith",
			"event driven", "event-driven", "apache kafka", "kafka", "rabbitmq",
			"message queue", "message broker", "pub/sub", "pubsub", "redis", "memcached",
			"distributed cache", "caching strategy", "sharding", "database sharding",
			"database partitioning", "kafka partitioning", "consistent hashing", "cap theorem",
			"rate limiter", "rate limiting", "api gateway", "circuit breaker", "saga pattern",
			"cqrs", "event sourcing", "outbox pattern", "idempotency", "scalability",
			"high availability", "fault tolerance", "leader election", "consensus algorithm",
			"raft consensus", "paxos", "zookeeper", "service mesh", "istio", "observability",
			"distributed tracing", "url shortener", "design uber", "design whatsapp",
			"design netflix", "design twitter", "design instagram", "design youtube", "design payment",
		},
	},
	{
		ID:          "lld",
		Name:        "Low-Level Design (LLD) & OOP",
		ShortName:   "LLD & OOP",
		Description: "Machine coding, SOLID principles, design patterns, OOP, UML, Clean Code",
		Keywords: []string{
			"lld", "low level design", "low-level design", "machine coding",
			"object oriented", "object-oriented", "oop", "oops concepts", "oops in java",
			"oops in c++", "oops in python", "oops tutorial", "oops interview",
			"solid principles", "design patterns", "design pattern", "singleton pattern",
			"factory pattern", "abstract factory", "strategy pattern", "observer pattern",
			"decorator pattern", "builder pattern", "adapter pattern", "proxy pattern",
			"chain of responsibility", "state pattern", "command pattern", "uml",
			"class diagram", "sequence diagram", "clean architecture", "hexagonal architecture",
			"domain driven design", "ddd", "refactoring", "clean code", "parking lot lld",
			"elevator system design", "splitwise design", "bookmyshow design", "chess lld",
		},
	},
	{
		ID:          "databases",
		Name:        "Databases & Storage",
		ShortName:   "Databases",
		Description: "SQL, NoSQL, PostgreSQL, MySQL, MongoDB, indexing, ACID, B-Trees, LSM trees",
		Keywords: []string{
			"sql", "nosql", "database", "databases", "dbms", "rdbms", "postgresql", "postgres",
			"mysql", "mariadb", "mongodb", "cassandra", "dynamodb", "sqlite", "oracle db",
			"sql server", "elasticsearch", "opensearch", "clickhouse", "cockroachdb", "neo4j",
			"graph database", "time series database", "acid properties", "b-tree", "b+ tree",
			"lsm tree", "database indexing", "query optimization", "explain analyze",
			"database normalization", "sql normalization", "1nf", "2nf", "3nf", "bcnf",
			"denormalization", "database transactions", "isolation levels", "mvcc",
			"write ahead log", "wal", "database replication", "data replication",
			"orm", "prisma", "drizzle", "supabase",
		},
	},
	{
		ID:          "os-linux",
		Name:        "Operating Systems & Linux",
		ShortName:   "OS & Linux",
		Description: "OS internals, Linux kernel, processes, threads, memory, bash, syscalls",
		Keywords: []string{
			"operating system", "operating systems", "linux", "unix", "linux kernel",
			"os kernel", "kernel module", "concurrency", "deadlock", "mutex", "semaphore",
			"race condition", "virtual memory", "memory paging", "memory segmentation",
			"segmentation fault", "segfault", "cpu scheduling", "context switch",
			"file system", "inode", "bash script", "bash scripting", "bash tutorial",
			"bash shell", "shell scripting", "zsh", "systemd", "posix", "syscall",
			"system call", "epoll", "io_uring", "memory management", "cpu cache",
			"computer architecture", "vim tutorial", "vim editor", "vim motions", "neovim", "tmux",
		},
	},
	{
		ID:          "web-dev",
		Name:        "Web Dev & JavaScript/TS",
		ShortName:   "Web Dev",
		Description: "JavaScript, TypeScript, React, Next.js, Node.js, Angular, CSS, REST, GraphQL",
		Keywords: []string{
			"javascript", "typescript", "ecmascript", "html", "css", "tailwind", "tailwindcss",
			"reactjs", "react.js", "react js", "react tutorial", "react hooks", "react router",
			"react query", "react redux", "react 18", "react 19", "react course", "react project",
			"next.js", "nextjs", "angular", "vuejs", "vue.js", "vue 3", "vue tutorial", "nuxtjs",
			"svelte", "sveltekit", "solidjs", "node.js", "nodejs", "deno", "bun.js",
			"express.js", "expressjs", "nestjs", "fastify", "webpack", "vitejs", "vite js",
			"vite react", "vite tutorial", "graphql", "rest api", "restful", "webassembly",
			"wasm", "service worker", "browser internals", "v8 engine", "event loop",
			"dom manipulation", "frontend", "front-end", "full stack", "fullstack",
			"web development", "chrome extension",
		},
	},
	{
		ID:          "languages",
		Name:        "Programming Languages",
		ShortName:   "Languages",
		Description: "Python, C, C++, C#/.NET, Go, Rust, Ruby, PHP, Compilers & LLVM",
		Keywords: []string{
			"python", "django", "fastapi", "python flask", "flask tutorial", "flask api",
			"flask web", "flask app", "c++", "cpp", "c programming", "c language",
			"c#", "csharp", ".net", "asp.net", "dotnet", "golang", "go lang", "go programming",
			"go tutorial", "goroutine", "goroutines", "rustlang", "rust programming",
			"rust tutorial", "rust lang", "rustacean", "borrow checker", "ruby on rails",
			"ruby programming", "php", "laravel", "elixir", "erlang", "haskell",
			"functional programming", "zig lang", "zig programming", "assembly language",
			"x86 assembly", "arm assembly", "compiler", "compilers", "compiler vs interpreter",
			"python interpreter", "bytecode interpreter", "llvm", "abstract syntax tree",
		},
	},
	{
		ID:          "devops-cloud",
		Name:        "Cloud, Docker & DevOps",
		ShortName:   "Cloud & DevOps",
		Description: "Docker, Kubernetes, AWS, GCP, Azure, Terraform, CI/CD, Prometheus, SRE",
		Keywords: []string{
			"docker", "dockerfile", "docker compose", "docker containers", "linux containers",
			"containerization", "kubernetes", "k8s", "helm chart", "helm charts",
			"kubernetes helm", "devops", "ci/cd", "cicd", "github actions", "gitlab ci",
			"jenkins", "argocd", "terraform", "ansible", "pulumi", "infrastructure as code",
			"aws", "amazon web services", "gcp", "google cloud", "azure", "cloudflare workers",
			"serverless", "aws lambda", "ec2", "amazon s3", "eks", "ecs",
			"prometheus monitoring", "prometheus grafana", "prometheus metrics", "grafana",
			"opentelemetry", "datadog", "sre", "site reliability", "cloud architecture", "cloud native",
		},
	},
	{
		ID:          "ai-ml",
		Name:        "AI, ML & Data Engineering",
		ShortName:   "AI & ML",
		Description: "Machine learning, deep learning, LLMs, RAG, PyTorch, Spark, data pipelines",
		Keywords: []string{
			"machine learning", "deep learning", "neural network", "neural networks",
			"transformer architecture", "llm", "llms", "large language model",
			"rag pipeline", "rag llm", "rag ai", "rag tutorial", "rag architecture",
			"agentic rag", "graphrag", "retrieval augmented generation", "fine-tuning",
			"fine tuning", "pytorch", "tensorflow", "scikit-learn", "langchain", "langgraph",
			"mcp server", "model context protocol", "vector database", "embeddings",
			"data science", "data engineering", "apache spark", "pyspark", "apache airflow",
			"dbt", "snowflake", "databricks", "mlops", "natural language processing",
			"nlp python", "nlp tutorial", "nlp deep learning", "computer vision", "cuda",
			"gpu programming", "ai agent", "ai agents", "agentic ai",
		},
	},
	{
		ID:          "swe-tools",
		Name:        "Git, Testing & SWE",
		ShortName:   "Git & SWE",
		Description: "Git/GitHub, testing, debugging, architecture, backend & coding interviews",
		Keywords: []string{
			"git", "github", "gitlab", "version control", "unit testing", "integration testing",
			"tdd", "test driven development", "playwright", "selenium", "cypress", "jest",
			"vitest", "postman", "swagger ui", "swagger api", "swagger spring", "openapi",
			"debugging", "code profiling", "cpu profiling", "memory profiling", "java profiling",
			"performance optimization", "code review", "software engineering", "software engineer",
			"software architecture", "software development", "coding interview",
			"technical interview", "sde interview", "backend development", "backend developer",
			"backend engineer", "programming", "coding tutorial", "learn to code",
			"computer science", "cs fundamentals", "developer roadmap", "vs code", "vscode", "intellij",
		},
	},
	{
		ID:          "security",
		Name:        "Cybersecurity & Auth",
		ShortName:   "Security",
		Description: "OAuth2, JWT, OWASP, cryptography, penetration testing, web security",
		Keywords: []string{
			"cybersecurity", "infosec", "owasp", "penetration testing", "pentesting",
			"ethical hacking", "cryptography", "encryption", "public key", "jwt", "oauth",
			"oauth2", "openid", "oidc", "sso", "rbac", "abac", "xss", "csrf",
			"sql injection", "zero trust", "devsecops", "reverse engineering",
			"buffer overflow", "bug bounty",
		},
	},
	{
		ID:          "mobile",
		Name:        "Mobile Development",
		ShortName:   "Mobile Dev",
		Description: "Android, Jetpack Compose, iOS, SwiftUI, Flutter, React Native",
		Keywords: []string{
			"android development", "android studio", "jetpack compose", "ios development",
			"swiftui", "swift programming", "swift tutorial", "swift lang", "xcode",
			"flutter", "dart programming", "dart tutorial", "react native",
			"kotlin multiplatform", "mobile app development",
		},
	},
}
