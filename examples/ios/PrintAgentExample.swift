// Print Agent iOS/macOS 调用示例（URLSession，零第三方依赖）。
// 适用于 iPhone/iPad Safari 之外的原生 App 集成；Swift 5.7+。
import Foundation

struct PrintAgent {
    let baseURL: URL
    var token: String = ""

    enum APIError: Error { case http(Int, String), invalidResponse }

    // 统一请求：解析 {"data":...} / {"error":...}
    func request<T: Decodable>(_ method: String, _ path: String, body: Data? = nil,
                               contentType: String = "application/json", as: T.Type) async throws -> T {
        var req = URLRequest(url: baseURL.appendingPathComponent(path))
        req.httpMethod = method
        if !token.isEmpty { req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization") }
        if let body { req.setValue(contentType, forHTTPHeaderField: "Content-Type"); req.httpBody = body }
        let (data, resp) = try await URLSession.shared.data(for: req)
        guard let http = resp as? HTTPURLResponse else { throw APIError.invalidResponse }
        if http.statusCode >= 400 {
            let msg = (try? JSONDecoder().decode(ErrorWrap.self, from: data))?.error.message ?? "未知错误"
            throw APIError.http(http.statusCode, msg)
        }
        return try JSONDecoder().decode(DataWrap<T>.self, from: data).data
    }

    struct DataWrap<T: Decodable>: Decodable { let data: T }
    struct ErrorWrap: Decodable { struct E: Decodable { let code: String; let message: String }; let error: E }
    struct LoginResult: Decodable { let token: String; let role: String }
    struct Printer: Decodable { let id: String; let name: String; let driver: String; let enabled: Bool }
    struct Job: Decodable { let id: String; let status: String; let error: String? }

    // 登录
    mutating func login(username: String, password: String) async throws {
        let body = try JSONEncoder().encode(["username": username, "password": password])
        let r: LoginResult = try await request("POST", "/api/v1/auth/login", body: body, as: LoginResult.self)
        token = r.token
    }

    // 打印机列表
    func printers() async throws -> [Printer] {
        try await request("GET", "/api/v1/printers", as: [Printer].self)
    }

    // 上传打印（multipart）
    func print(fileURL: URL, printerID: String, copies: Int = 1) async throws -> Job {
        let boundary = "Boundary-\(UUID().uuidString)"
        var body = Data()
        func field(_ name: String, _ value: String) {
            body.append("--\(boundary)\r\nContent-Disposition: form-data; name=\"\(name)\"\r\n\r\n\(value)\r\n".data(using: .utf8)!)
        }
        field("printer_id", printerID)
        field("options", "{\"copies\":\(copies)}")
        field("idempotency_key", UUID().uuidString)
        body.append("--\(boundary)\r\nContent-Disposition: form-data; name=\"file\"; filename=\"\(fileURL.lastPathComponent)\"\r\nContent-Type: application/octet-stream\r\n\r\n".data(using: .utf8)!)
        body.append(try Data(contentsOf: fileURL))
        body.append("\r\n--\(boundary)--\r\n".data(using: .utf8)!)
        return try await request("POST", "/api/v1/jobs", body: body,
                                 contentType: "multipart/form-data; boundary=\(boundary)", as: Job.self)
    }

    // 查询任务
    func job(id: String) async throws -> Job {
        try await request("GET", "/api/v1/jobs/\(id)", as: Job.self)
    }
}

// 用法示例（async 上下文）：
// var agent = PrintAgent(baseURL: URL(string: "http://192.168.1.100:17890")!)
// try await agent.login(username: "admin", password: "password123")
// let printers = try await agent.printers()
// let job = try await agent.print(fileURL: docURL, printerID: printers[0].id)
// let final = try await agent.job(id: job.id)