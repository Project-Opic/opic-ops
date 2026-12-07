import base64, json, os, subprocess, sys, time, urllib.request, websocket

BASE_UI = sys.argv[1] if len(sys.argv) > 1 else 'http://10.26.8.157:8088'
BASE_API = sys.argv[2] if len(sys.argv) > 2 else 'http://10.26.8.157:9680'
OUT_DIR = sys.argv[3] if len(sys.argv) > 3 else '/tmp/fs3_screenshots'
UA = 'opic-test-cdp/1.0'

os.makedirs(OUT_DIR, exist_ok=True)

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from decode_captcha import decode_svg

def api_request(method, path, body=None, headers=None):
    url = BASE_API + path
    data = json.dumps(body).encode() if body is not None else None
    h = {'User-Agent': UA}
    if headers: h.update(headers)
    if data and 'Content-Type' not in h: h['Content-Type'] = 'application/json'
    req = urllib.request.Request(url, data=data, headers=h, method=method)
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.load(r)

def get_token():
    cap = api_request('GET', '/api/auth/captcha')
    svg = base64.b64decode(cap['data']['image'].split(',', 1)[1]).decode()
    code = decode_svg(svg)
    resp = api_request('POST', '/api/auth/login', {
        'username': 'admin', 'password': 'admin123',
        'captcha_id': cap['data']['captcha_id'], 'captcha_code': code,
    })
    if resp['returnInfo']['returnCode'] != 'SUC0000':
        raise RuntimeError(f'login failed: {resp}')
    return resp['data']['token']

def start_chrome():
    proc = subprocess.Popen([
        '/usr/bin/chromium',
        '--headless=new',
        '--no-sandbox',
        '--disable-gpu',
        '--disable-dev-shm-usage',
        '--remote-debugging-port=9222',
        '--remote-allow-origins=*',
        '--window-size=1920,1080',
        '--user-agent=' + UA,
        'about:blank',
    ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(30):
        try:
            with urllib.request.urlopen('http://127.0.0.1:9222/json/version', timeout=1) as r:
                r.read()
                return proc
        except Exception:
            time.sleep(0.5)
    raise RuntimeError('chromium debug port not ready')

def get_ws_url():
    with urllib.request.urlopen('http://127.0.0.1:9222/json/list', timeout=10) as r:
        tabs = json.load(r)
    return tabs[0]['webSocketDebuggerUrl']

def cdp(ws, method, params=None):
    params = params or {}
    req_id = int(time.time() * 1000000) % (2**31)
    ws.send(json.dumps({'id': req_id, 'method': method, 'params': params}))
    while True:
        msg = json.loads(ws.recv())
        if msg.get('id') == req_id:
            return msg.get('result')

def enable(ws):
    cdp(ws, 'Runtime.enable')
    cdp(ws, 'Page.enable')
    cdp(ws, 'DOM.enable')
    cdp(ws, 'Network.enable')

def navigate(ws, url, wait_text=None, timeout=30):
    cdp(ws, 'Page.navigate', {'url': url})
    end = time.time() + timeout
    while time.time() < end:
        time.sleep(0.8)
        if wait_text:
            res = cdp(ws, 'Runtime.evaluate', {'expression': f'document.body && document.body.innerText.includes({json.dumps(wait_text)})'})
            if res and res.get('result', {}).get('value'):
                return
        else:
            res = cdp(ws, 'Runtime.evaluate', {'expression': 'document.readyState'})
            if res and res.get('result', {}).get('value') == 'complete':
                time.sleep(1)
                return

def screenshot(ws, name):
    res = cdp(ws, 'Page.captureScreenshot', {'format': 'png'})
    path = os.path.join(OUT_DIR, name + '.png')
    with open(path, 'wb') as f:
        f.write(base64.b64decode(res['data']))
    return path

def eval_js(ws, expr):
    return cdp(ws, 'Runtime.evaluate', {'expression': expr, 'awaitPromise': True})

def click_text(ws, text):
    # click element containing text (button)
    expr = f'''
    (function() {{
      const el = Array.from(document.querySelectorAll('button, a, span')).find(e => e.textContent.includes({json.dumps(text)}));
      if (el) {{ el.click(); return true; }}
      return false;
    }})()
    '''
    return eval_js(ws, expr)

def main():
    token = get_token()
    print(f'[INFO] token obtained')
    proc = start_chrome()
    try:
        ws_url = get_ws_url()
        ws = websocket.create_connection(ws_url, timeout=30)
        enable(ws)

        # login via localStorage token
        navigate(ws, BASE_UI + '/login', wait_text='登录')
        eval_js(ws, f"localStorage.setItem('cp_token', {json.dumps(token)});")
        print('[INFO] token injected into localStorage')

        cases = [
            ('01-login-page', '/login', '登录'),
            ('02-fs3-cluster-list', '/fs3/clusters', 'opic-uat-k8s'),
            ('03-fs3-install-wizard', '/fs3/install/2', '安装向导'),
            ('04-fs3-dashboard', '/fs3/dashboard?cluster=1', '3FS'),
            ('05-fs3-nodes', '/fs3/nodes?cluster=1', '节点'),
            ('06-fs3-disks', '/fs3/disks?cluster=1', '磁盘'),
            ('07-fs3-pools', '/fs3/pools?cluster=1', '存储池'),
            ('08-fs3-inspections', '/fs3/inspections?cluster=1', '巡检'),
        ]
        for name, path, wait in cases:
            navigate(ws, BASE_UI + path, wait_text=wait)
            path_png = screenshot(ws, name)
            print(f'[SCREENSHOT] {name} -> {path_png}')

        # detect action on cluster list
        navigate(ws, BASE_UI + '/fs3/clusters', wait_text='opic-uat-k8s')
        click_text(ws, '探测')
        time.sleep(2)
        screenshot(ws, '09-fs3-detect-modal')
        print('[SCREENSHOT] 09-fs3-detect-modal')

        ws.close()
    finally:
        proc.terminate()
        proc.wait()

if __name__ == '__main__':
    main()
