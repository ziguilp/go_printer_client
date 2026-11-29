<?php
/**
 * Print Agent PHP 调用示例（仅依赖 curl 扩展）。
 * 运行：php example.php /path/to/document.pdf
 */
$BASE = getenv('PRINT_AGENT_URL') ?: 'http://127.0.0.1:17890';
$USER = 'admin';
$PASS = 'password123';

function req(string $method, string $path, $body = null, string $token = '', bool $isForm = false): array {
    global $BASE;
    $ch = curl_init($BASE . $path);
    $headers = [];
    if ($token !== '') $headers[] = 'Authorization: Bearer ' . $token;
    if ($body !== null && !$isForm) {
        $headers[] = 'Content-Type: application/json';
        curl_setopt($ch, CURLOPT_POSTFIELDS, json_encode($body));
    } elseif ($isForm) {
        curl_setopt($ch, CURLOPT_POSTFIELDS, $body);
    }
    curl_setopt_array($ch, [
        CURLOPT_CUSTOMREQUEST => $method,
        CURLOPT_RETURNTRANSFER => true,
        CURLOPT_HTTPHEADER => $headers,
        CURLOPT_TIMEOUT => 120,
    ]);
    $resp = curl_exec($ch);
    $code = curl_getinfo($ch, CURLINFO_HTTP_CODE);
    curl_close($ch);
    $data = json_decode($resp, true);
    if ($code >= 400) {
        fwrite(STDERR, "API 错误: " . ($data['error']['message'] ?? $resp) . "\n");
        exit(1);
    }
    return $data['data'] ?? [];
}

// 1. 登录
$login = req('POST', '/api/v1/auth/login', ['username' => $USER, 'password' => $PASS]);
$token = $login['token'];

// 2. 打印机列表
$printers = req('GET', '/api/v1/printers', null, $token);
if (count($printers) === 0) { fwrite(STDERR, "无打印机\n"); exit(1); }
$printerId = $printers[0]['id'];
echo "使用打印机: {$printers[0]['name']}\n";

// 3. 上传打印
$file = $argv[1] ?? __DIR__ . '/sample.txt';
$job = req('POST', '/api/v1/jobs', [
    'file' => new CURLFile($file),
    'printer_id' => $printerId,
    'options' => json_encode(['copies' => 1]),
    'idempotency_key' => 'php-' . time(),
], $token, true);
echo "任务: {$job['id']} ({$job['status']})\n";

// 4. 轮询终态
for ($i = 0; $i < 60; $i++) {
    $j = req('GET', '/api/v1/jobs/' . $job['id'], null, $token);
    if (in_array($j['status'], ['COMPLETED', 'FAILED', 'CANCELLED', 'UNKNOWN'])) {
        echo "最终状态: {$j['status']} {$j['error']}\n";
        break;
    }
    sleep(1);
}