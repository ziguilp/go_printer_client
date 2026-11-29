// Print Agent Android 调用示例（HttpURLConnection，零第三方依赖）。
// Kotlin 1.8+；网络操作请在协程 Dispatchers.IO 中调用。
package com.example.printagent

import org.json.JSONObject
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import java.util.UUID

class PrintAgentClient(private val baseUrl: String, var token: String = "") {

    class ApiException(val code: String, message: String) : Exception(message)

    // 统一请求：解析 {"data":...} / {"error":...}
    private fun request(method: String, path: String, body: ByteArray? = null,
                        contentType: String = "application/json"): JSONObject {
        val conn = URL(baseUrl + path).openConnection() as HttpURLConnection
        conn.requestMethod = method
        conn.connectTimeout = 15000
        conn.readTimeout = 120000
        if (token.isNotEmpty()) conn.setRequestProperty("Authorization", "Bearer $token")
        if (body != null) {
            conn.setRequestProperty("Content-Type", contentType)
            conn.doOutput = true
            conn.outputStream.use { it.write(body) }
        }
        val code = conn.responseCode
        val stream = if (code >= 400) conn.errorStream else conn.inputStream
        val text = stream?.bufferedReader()?.use { it.readText() } ?: "{}"
        val json = JSONObject(text)
        if (code >= 400) {
            val err = json.optJSONObject("error")
            throw ApiException(err?.optString("code") ?: "http_$code",
                err?.optString("message") ?: "请求失败")
        }
        return json.optJSONObject("data") ?: JSONObject()
    }

    // 登录
    fun login(username: String, password: String) {
        val body = JSONObject().put("username", username).put("password", password)
        val data = request("POST", "/api/v1/auth/login", body.toString().toByteArray())
        token = data.getString("token")
    }

    // 打印机列表（返回 id/name/driver 三元组）
    fun printers(): List<Triple<String, String, String>> {
        val conn = URL("$baseUrl/api/v1/printers").openConnection() as HttpURLConnection
        conn.setRequestProperty("Authorization", "Bearer $token")
        val json = JSONObject(conn.inputStream.bufferedReader().use { it.readText() })
        val arr = json.getJSONArray("data")
        return (0 until arr.length()).map {
            val o = arr.getJSONObject(it)
            Triple(o.getString("id"), o.getString("name"), o.getString("driver"))
        }
    }

    // 上传打印（multipart）
    fun print(file: File, printerId: String, copies: Int = 1): String {
        val boundary = "Boundary-${UUID.randomUUID()}"
        val out = java.io.ByteArrayOutputStream()
        fun field(name: String, value: String) {
            out.write("--$boundary\r\nContent-Disposition: form-data; name=\"$name\"\r\n\r\n$value\r\n".toByteArray())
        }
        field("printer_id", printerId)
        field("options", "{\"copies\":$copies}")
        field("idempotency_key", UUID.randomUUID().toString())
        out.write("--$boundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"${file.name}\"\r\nContent-Type: application/octet-stream\r\n\r\n".toByteArray())
        out.write(file.readBytes())
        out.write("\r\n--$boundary--\r\n".toByteArray())
        val data = request("POST", "/api/v1/jobs", out.toByteArray(),
            "multipart/form-data; boundary=$boundary")
        return data.getString("id")
    }

    // 查询任务状态
    fun jobStatus(jobId: String): String =
        request("GET", "/api/v1/jobs/$jobId").getString("status")

    // 等待终态
    fun waitJob(jobId: String, timeoutMs: Long = 60000): String {
        val deadline = System.currentTimeMillis() + timeoutMs
        while (System.currentTimeMillis() < deadline) {
            val st = jobStatus(jobId)
            if (st in listOf("COMPLETED", "FAILED", "CANCELLED", "UNKNOWN")) return st
            Thread.sleep(1000)
        }
        return "TIMEOUT"
    }
}

// 用法示例：
// val client = PrintAgentClient("http://192.168.1.100:17890")
// client.login("admin", "password123")
// val (id, name, _) = client.printers().first()
// val jobId = client.print(File("/sdcard/Download/doc.pdf"), id)
// val result = client.waitJob(jobId)