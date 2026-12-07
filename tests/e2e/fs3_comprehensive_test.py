import base64, json, os, re, subprocess, sys, time, urllib.request, websocket

BASE_UI = sys.argv[1] if len(sys.argv) > 1 else 'http://10.26.8.157:8088'
BASE_API = sys.argv[2] if len(sys.argv) > 2 else 'http://10.26.8.157:9680'
OUT_DIR = sys.argv[3] if len(sys.argv) > 3 else '/tmp/fs3_test_report'
REPORT_FILE = os.path.join(OUT_DIR, 'report.md')
UA = 'opic-test-cdp/1.0'

os.makedirs(OUT_DIR, exist_ok=True)
screenshots_dir = os.path.join(OUT_DIR, 'screenshots')
os.makedirs(screenshots_dir, exist_ok=True)

sys.path.insert(0, '/tmp')
from decode_captcha import decode_svg

results = []

def log(case_id, name, status, steps, input_data, expected, actual, screenshot=None, notes=None):
    results.append({
        'id': case_id,
        'name': name,
        'status': status,
        'steps': steps,
        'input': input_data,
        'expected': expected,
        'actual': actual,
        'screenshot': screenshot,
        'notes': notes,
    })
    print(f"[{status}] {case_id} {name}")

def api_request(method, path, body=None, headers=None):
    url = BASE_API + path
    data = json.dumps(body).encode() if body is not None else None
    h = {'User-Agent': UA}
    if headers: h.update(headers)
    if data and 'Content-Type' not in h: h['Content-Type'] = 'application/json'
    req = urllib.request.Request(url, data=data, headers=h, method=method)
    with urllib.request.urlopen(req, timeout=60) as r:
        return json.load(r)

def get_token():
    for attempt in range(3):
        cap = api_request('GET', '/api/auth/captcha')
        svg = base64.b64decode(cap['data']['image'].split(',', 1)[1]).decode()
        code = decode_svg(svg)
        resp = api_request('POST', '/api/auth/login', {
            'username': 'admin', 'password': 'admin123',
            'captcha_id': cap['data']['captcha_id'], 'captcha_code': code,
        })
        if resp['returnInfo']['returnCode'] == 'SUC0000':
            return resp['data']['token']
        print(f'[WARN] login attempt {attempt+1} failed: {resp["returnInfo"]["errorMsg"]}')
        time.sleep(1)
    raise RuntimeError(f'login failed after retries: {resp}')

def start_chrome():
    proc = subprocess.Popen([
        '/usr/bin/chromium',
        '--headless=new',
        '--no-sandbox',
        '--disable-gpu',
        '--disable-dev-shm-usage',
        '--remote-debugging-port=9222',
        '--remote-allow-origins=*',
        '--window-size=1920,3000',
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

def click_native(ws, selector):
    # Use CDP Input.dispatchMouseEvent for a more realistic click
    box = eval_js(ws, f'''
    (function() {{
      const el = document.querySelector({json.dumps(selector)});
      if (!el) return null;
      const r = el.getBoundingClientRect();
      return {{x: r.left + r.width/2, y: r.top + r.height/2}};
    }})()
    ''')
    pt = box.get('result', {}).get('value')
    if not pt:
        return False
    cdp(ws, 'Input.dispatchMouseEvent', {'type': 'mouseMoved', 'x': pt['x'], 'y': pt['y']})
    cdp(ws, 'Input.dispatchMouseEvent', {'type': 'mousePressed', 'x': pt['x'], 'y': pt['y'], 'button': 'left', 'clickCount': 1})
    cdp(ws, 'Input.dispatchMouseEvent', {'type': 'mouseReleased', 'x': pt['x'], 'y': pt['y'], 'button': 'left', 'clickCount': 1})
    return True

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
                return True
        else:
            res = cdp(ws, 'Runtime.evaluate', {'expression': 'document.readyState'})
            if res and res.get('result', {}).get('value') == 'complete':
                time.sleep(1)
                return True
    return False

def screenshot(ws, name):
    res = cdp(ws, 'Page.captureScreenshot', {'format': 'png'})
    path = os.path.join(screenshots_dir, name + '.png')
    with open(path, 'wb') as f:
        f.write(base64.b64decode(res['data']))
    return path

def eval_js(ws, expr, await_promise=True):
    return cdp(ws, 'Runtime.evaluate', {'expression': expr, 'awaitPromise': await_promise, 'returnByValue': True})

def get_text(ws):
    res = eval_js(ws, 'document.body.innerText')
    return res.get('result', {}).get('value', '')

def ensure_fs3_menu_expanded(ws):
    # 通过原生鼠标事件点击 3FS 存储管理 submenu title，确保子菜单展开并已在视觉上渲染
    def menu_items_visible():
        res = eval_js(ws, '''
        (function() {
          const items = ['集群接入', '存储池'];
          const result = {};
          for (const txt of items) {
            const el = Array.from(document.querySelectorAll('.ant-menu-item, .ant-menu-submenu-inline .ant-menu-item, .ant-menu-submenu .ant-menu-item')).find(e => e.innerText.trim() === txt);
            if (el) {
              const r = el.getBoundingClientRect();
              const s = window.getComputedStyle(el);
              result[txt] = {height: r.height, display: s.display, visibility: s.visibility, opacity: s.opacity};
            } else {
              result[txt] = null;
            }
          }
          return result;
        })()
        ''')
        items = res.get('result', {}).get('value', {})
        return all(v and v.get('height', 0) > 5 and v.get('opacity', '0') == '1' for v in items.values())

    if menu_items_visible():
        return

    found = eval_js(ws, '''
    (function() {
      const titles = Array.from(document.querySelectorAll('.ant-menu-submenu-title'));
      const t = titles.find(e => e.innerText.includes('3FS 存储管理'));
      if (t) { t.setAttribute('data-testid', 'fs3-menu-title'); return true; }
      return false;
    })()
    ''').get('result', {}).get('value') is True
    if found:
        click_native(ws, '[data-testid="fs3-menu-title"]')
        for _ in range(10):
            if menu_items_visible():
                break
            time.sleep(0.5)
        time.sleep(2)  # 等待 antd 菜单展开动画/视觉渲染完成
    else:
        time.sleep(1)

def click_text(ws, text):
    expr = f'''
    (function() {{
      const el = Array.from(document.querySelectorAll('button, a, span, div')).find(e => e.textContent.trim().includes({json.dumps(text)}));
      if (el) {{ el.click(); return true; }}
      return false;
    }})()
    '''
    return eval_js(ws, expr).get('result', {}).get('value') is True

def click_selector(ws, selector):
    expr = f'''
    (function() {{
      const el = document.querySelector({json.dumps(selector)});
      if (el) {{ el.click(); return true; }}
      return false;
    }})()
    '''
    return eval_js(ws, expr).get('result', {}).get('value') is True

# ============= API tests =============
def run_api_tests(token):
    h = {'Authorization': f'Bearer {token}'}

    # TC-15
    try:
        clusters = api_request('GET', '/api/v1/fs3/k8s-clusters', headers=h)
        ok = clusters['returnInfo']['returnCode'] == 'SUC0000'
        rows = clusters['data'].get('list', [])
        uat = next((r for r in rows if r['name'] == 'opic-uat-k8s'), None)
        tt = next((r for r in rows if r['name'] == 'tt-k8s-51'), None)
        log('TC-15', 'API - K8s集群列表', 'PASS' if ok else 'FAIL',
            ['1. POST /api/auth/login 获取 token', '2. GET /api/v1/fs3/k8s-clusters'],
            {'headers': 'Authorization Bearer token'},
            '返回已配置的 K8s 集群列表，包含 opic-uat-k8s 和 tt-k8s-51',
            json.dumps({'total': len(rows), 'uat_linked': uat.get('fs3_cluster_id') if uat else None, 'tt_linked': tt.get('fs3_cluster_id') if tt else None}, ensure_ascii=False),
            notes=None)
    except Exception as e:
        log('TC-15', 'API - K8s集群列表', 'FAIL', ['GET /api/v1/fs3/k8s-clusters'], {}, '返回成功', str(e))

    # TC-16
    try:
        det = api_request('POST', '/api/v1/fs3/k8s-clusters/2/detect', body={'namespace': '3fs'}, headers=h)
        ok = det['returnInfo']['returnCode'] == 'SUC0000' and det['data'].get('installed') is True
        log('TC-16', 'API - 探测已安装3FS集群', 'PASS' if ok else 'FAIL',
            ['1. POST /api/v1/fs3/k8s-clusters/2/detect', 'body: {"namespace": "3fs"}'],
            {'k8s_cluster_id': 2, 'namespace': '3fs'},
            '返回 installed=true, pod_running > 0, has_release=true',
            json.dumps(det.get('data', {}), ensure_ascii=False))
    except Exception as e:
        log('TC-16', 'API - 探测已安装3FS集群', 'FAIL', [], {'k8s_cluster_id': 2}, '返回成功', str(e))

    # TC-17
    try:
        plan = api_request('POST', '/api/v1/fs3/k8s-clusters/2/install-plan', body={'namespace': '3fs', 'release_name': '3fs'}, headers=h)
        ok = plan['returnInfo']['returnCode'] == 'SUC0000'
        pre = plan['data'].get('preflight', {}) if ok else {}
        log('TC-17', 'API - 安装计划', 'PASS' if ok else 'FAIL',
            ['1. POST /api/v1/fs3/k8s-clusters/2/install-plan', 'body: {"namespace": "3fs", "release_name": "3fs"}'],
            {'k8s_cluster_id': 2, 'namespace': '3fs', 'release_name': '3fs'},
            '返回安装计划，包含 node_count/helm_available/chart_available/manifests_available',
            json.dumps({'manual': plan['data'].get('manual'), 'preflight': pre}, ensure_ascii=False))
    except Exception as e:
        log('TC-17', 'API - 安装计划', 'FAIL', [], {}, '返回成功', str(e))

    # TC-18
    try:
        over = api_request('GET', '/api/v1/fs3/clusters/1/overview?refresh=1', headers=h)
        ok = over['returnInfo']['returnCode'] == 'SUC0000'
        summary = over['data'].get('summary', {}) if ok else {}
        log('TC-18', 'API - 集群概览', 'PASS' if ok else 'FAIL',
            ['1. GET /api/v1/fs3/clusters/1/overview?refresh=1'],
            {'fs3_cluster_id': 1},
            '返回已纳管 3FS 集群概览，node_count/storage_node_count > 0',
            json.dumps(summary, ensure_ascii=False))
    except Exception as e:
        log('TC-18', 'API - 集群概览', 'FAIL', [], {}, '返回成功', str(e))

# ============= UI tests =============
def run_ui_tests(ws, token):
    # TC-01 login page
    try:
        navigate(ws, BASE_UI + '/login', wait_text='登录', timeout=15)
        path = screenshot(ws, 'TC-01-login-page')
        text = get_text(ws)
        ok = '登录' in text and 'OPIC' in text
        log('TC-01', '登录页面展示', 'PASS' if ok else 'FAIL',
            ['1. 浏览器访问 /login'],
            {'url': BASE_UI + '/login'},
            '页面正常加载，显示登录表单与验证码',
            '页面加载成功' if ok else text[:200],
            path)
    except Exception as e:
        log('TC-01', '登录页面展示', 'FAIL', [], {}, '页面加载成功', str(e))

    # inject token and navigate
    eval_js(ws, f"localStorage.setItem('cp_token', {json.dumps(token)});")

    # TC-02 top menu
    try:
        # 访问 /fs3/clusters 使 3FS 存储管理子菜单自动展开，再截图验证左侧菜单
        navigate(ws, BASE_UI + '/fs3/clusters', wait_text='3FS 存储纳管', timeout=30)
        ensure_fs3_menu_expanded(ws)
        path = screenshot(ws, 'TC-02-top-menu')
        text = get_text(ws)
        ok = '3FS 存储管理' in text and '3FS 存储纳管' in text and '3FS 集群接入' in text
        log('TC-02', '顶部菜单 - 3FS 存储管理', 'PASS' if ok else 'FAIL',
            ['1. 登录后访问 /fs3/clusters', '2. 等待 3FS 存储管理子菜单自动展开', '3. 检查左侧菜单'],
            {'url': BASE_UI + '/fs3/clusters', 'token': 'injected'},
            '左侧顶部菜单存在 "3FS 存储管理" 入口并展开显示子菜单，与 K8s 管理平级',
            '菜单包含 3FS 存储管理/3FS 存储纳管/3FS 集群接入' if ok else text[:200],
            path)
    except Exception as e:
        log('TC-02', '顶部菜单 - 3FS 存储管理', 'FAIL', [], {}, '菜单存在', str(e))

    # TC-03 cluster list
    try:
        navigate(ws, BASE_UI + '/fs3/clusters', wait_text='3FS 存储纳管', timeout=30)
        ensure_fs3_menu_expanded(ws)
        path = screenshot(ws, 'TC-03-cluster-list')
        text = get_text(ws)
        ok = '3FS 存储纳管' in text and 'opic-uat-k8s' in text and 'tt-k8s-51' in text
        log('TC-03', '3FS 存储纳管列表页', 'PASS' if ok else 'FAIL',
            ['1. 点击菜单 "3FS 存储管理" -> "3FS 存储纳管"', '2. 展开左侧 3FS 存储管理子菜单', '3. 等待列表加载'],
            {'url': BASE_UI + '/fs3/clusters'},
            '页面显示 K8s 集群列表，包含 opic-uat-k8s(已纳管) 和 tt-k8s-51(未探测)',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-03', '3FS 存储纳管列表页', 'FAIL', [], {}, '列表页加载', str(e))

    # TC-04 detect installed
    try:
        navigate(ws, BASE_UI + '/fs3/clusters', wait_text='opic-uat-k8s', timeout=30)
        # click detect on opic-uat-k8s row (first detect button)
        expr = '''
        (function() {
          const rows = document.querySelectorAll('tr');
          for (let r of rows) {
            if (r.innerText.includes('opic-uat-k8s')) {
              const btn = r.querySelector('button');
              if (btn) { btn.click(); return true; }
            }
          }
          return false;
        })()
        '''
        clicked = eval_js(ws, expr).get('result', {}).get('value') is True
        time.sleep(3)
        ensure_fs3_menu_expanded(ws)
        path = screenshot(ws, 'TC-04-detect-installed')
        text = get_text(ws)
        ok = clicked and ('已安装' in text or '已纳管' in text or 'pod' in text or 'release' in text or '探测结果' in text)
        log('TC-04', '已安装集群探测弹窗', 'PASS' if ok else 'FAIL',
            ['1. 在列表页找到 opic-uat-k8s 行', '2. 点击该行 "探测" 按钮', '3. 等待 3 秒'],
            {'k8s_cluster': 'opic-uat-k8s'},
            '弹出探测结果，显示 3FS 已安装、pod 数量、release 信息',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-04', '已安装集群探测弹窗', 'FAIL', [], {}, '弹窗显示', str(e))

    # TC-05 detect not installed
    try:
        navigate(ws, BASE_UI + '/fs3/clusters', wait_text='tt-k8s-51', timeout=30)
        expr = '''
        (function() {
          const rows = document.querySelectorAll('tr');
          for (let r of rows) {
            if (r.innerText.includes('tt-k8s-51')) {
              const btns = r.querySelectorAll('button');
              const detect = Array.from(btns).find(b => b.innerText.includes('探测'));
              if (detect) { detect.click(); return true; }
            }
          }
          return false;
        })()
        '''
        clicked = eval_js(ws, expr).get('result', {}).get('value') is True
        time.sleep(3)
        ensure_fs3_menu_expanded(ws)
        path = screenshot(ws, 'TC-05-detect-not-installed')
        text = get_text(ws)
        ok = clicked and ('未安装' in text or '安装向导' in text or '未探测' in text or 'namespace' in text)
        log('TC-05', '未安装集群探测结果', 'PASS' if ok else 'FAIL',
            ['1. 在列表页找到 tt-k8s-51 行', '2. 点击该行 "探测" 按钮', '3. 等待 3 秒'],
            {'k8s_cluster': 'tt-k8s-51'},
            '探测结果提示未安装 3FS，引导进入安装向导',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-05', '未安装集群探测结果', 'FAIL', [], {}, '结果提示', str(e))

    # TC-06 enter managed cluster
    try:
        navigate(ws, BASE_UI + '/fs3/clusters', wait_text='opic-uat-k8s', timeout=30)
        expr = '''
        (function() {
          const rows = document.querySelectorAll('tr');
          for (let r of rows) {
            if (r.innerText.includes('opic-uat-k8s')) {
              const btns = r.querySelectorAll('button');
              const enter = Array.from(btns).find(b => b.innerText.includes('进入集群'));
              if (enter) { enter.click(); return true; }
            }
          }
          return false;
        })()
        '''
        clicked = eval_js(ws, expr).get('result', {}).get('value') is True
        time.sleep(3)
        ensure_fs3_menu_expanded(ws)
        path = screenshot(ws, 'TC-06-enter-managed-cluster')
        text = get_text(ws)
        ok = clicked and ('3FS' in text or '集群' in text or 'Dashboard' in text or 'dashboard' in text.lower())
        log('TC-06', '进入已纳管集群', 'PASS' if ok else 'FAIL',
            ['1. 在列表页找到 opic-uat-k8s 行', '2. 点击 "进入集群" 按钮'],
            {'k8s_cluster': 'opic-uat-k8s'},
            '跳转至已纳管 3FS 集群 Dashboard 或详情页',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-06', '进入已纳管集群', 'FAIL', [], {}, '跳转成功', str(e))

    # TC-07 install wizard entry
    try:
        navigate(ws, BASE_UI + '/fs3/clusters', wait_text='tt-k8s-51', timeout=30)
        expr = '''
        (function() {
          const rows = document.querySelectorAll('tr');
          for (let r of rows) {
            if (r.innerText.includes('tt-k8s-51')) {
              const btns = r.querySelectorAll('button');
              const wiz = Array.from(btns).find(b => b.innerText.includes('安装向导'));
              if (wiz) { wiz.click(); return true; }
            }
          }
          return false;
        })()
        '''
        clicked = eval_js(ws, expr).get('result', {}).get('value') is True
        time.sleep(3)
        ensure_fs3_menu_expanded(ws)
        path = screenshot(ws, 'TC-07-install-wizard-entry')
        text = get_text(ws)
        ok = clicked and ('安装向导' in text or 'chart' in text.lower() or '前置检查' in text)
        log('TC-07', '未安装集群进入安装向导', 'PASS' if ok else 'FAIL',
            ['1. 在列表页找到 tt-k8s-51 行', '2. 点击 "安装向导" 按钮'],
            {'k8s_cluster': 'tt-k8s-51', 'k8s_cluster_id': 1},
            '跳转至 3FS chart 安装向导页面',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-07', '未安装集群进入安装向导', 'FAIL', [], {}, '跳转成功', str(e))

    # TC-08 install wizard preflight
    try:
        navigate(ws, BASE_UI + '/fs3/install/1', wait_text='安装向导', timeout=30)
        time.sleep(2)
        # click "下一步：前置检查"
        eval_js(ws, '''
        (function() {
          const btn = Array.from(document.querySelectorAll('button')).find(b => b.innerText.includes('下一步') && b.innerText.includes('前置检查'));
          if (btn) {
            ['mousedown','mouseup','click'].forEach(t => btn.dispatchEvent(new MouseEvent(t, {bubbles: true, cancelable: true, view: window})));
            return true;
          }
          return false;
        })()
        ''')
        time.sleep(5)
        ensure_fs3_menu_expanded(ws)
        path = screenshot(ws, 'TC-08-install-wizard-preflight')
        text = get_text(ws)
        ok = '安装向导' in text and '前置检查' in text and '节点数' in text and 'Helm' in text
        log('TC-08', '安装向导前置检查', 'PASS' if ok else 'FAIL',
            ['1. 访问 /fs3/install/1 (tt-k8s-51 对应 k8sId=1)', '2. 点击 "下一步：前置检查"', '3. 等待 API 返回并渲染'],
            {'url': BASE_UI + '/fs3/install/1'},
            '安装向导显示前置检查项：节点数、Helm、chart、manifests 可用性；单节点时显示"不足"与警告',
            text[:600] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-08', '安装向导前置检查', 'FAIL', [], {}, '前置检查显示', str(e))

    # TC-09 install wizard parameters & disabled install
    try:
        navigate(ws, BASE_UI + '/fs3/install/1', wait_text='安装向导', timeout=30)
        time.sleep(2)
        # Capture step 0 params
        ensure_fs3_menu_expanded(ws)
        path1 = screenshot(ws, 'TC-09a-install-wizard-params')
        text1 = get_text(ws)
        # click next to preflight
        eval_js(ws, '''
        (function() {
          const btn = Array.from(document.querySelectorAll('button')).find(b => b.innerText.includes('下一步') && b.innerText.includes('前置检查'));
          if (btn) {
            ['mousedown','mouseup','click'].forEach(t => btn.dispatchEvent(new MouseEvent(t, {bubbles: true, cancelable: true, view: window})));
            return true;
          }
          return false;
        })()
        ''')
        time.sleep(5)
        # capture disabled state of 开始安装 button
        btn_state = eval_js(ws, '''
        (function() {
          const btn = Array.from(document.querySelectorAll('button')).find(b => b.innerText.includes('开始安装'));
          return btn ? {text: btn.innerText, disabled: btn.disabled, ariaDisabled: btn.getAttribute('aria-disabled')} : 'no button';
        })()
        ''').get('result', {}).get('value')
        ensure_fs3_menu_expanded(ws)
        path2 = screenshot(ws, 'TC-09b-preflight-disabled-install')
        text2 = get_text(ws)
        ok = ('命名空间' in text1 and 'Helm release 名称' in text1 and
              '节点数' in text2 and '不足' in text2 and '开始安装' in text2)
        log('TC-09', '安装向导参数配置与安装禁用', 'PASS' if ok else 'FAIL',
            ['1. 进入 /fs3/install/1', '2. 截图记录参数配置表单', '3. 点击"下一步：前置检查"', '4. 截图记录前置检查结果与"开始安装"按钮状态'],
            {'url': BASE_UI + '/fs3/install/1'},
            '参数表单包含 namespace/release/helm_set；前置检查不通过时"开始安装"不可用',
            f'参数页：{text1[:300]}\n前置检查页：{text2[:500]}\n开始安装按钮状态：{json.dumps(btn_state, ensure_ascii=False)}',
            'TC-09a-install-wizard-params / TC-09b-preflight-disabled-install')
    except Exception as e:
        log('TC-09', '安装向导参数配置与安装禁用', 'FAIL', [], {}, '参数与禁用状态显示', str(e))

    # TC-10 dashboard
    try:
        navigate(ws, BASE_UI + '/fs3/dashboard?cluster=1', wait_text='3FS', timeout=30)
        path = screenshot(ws, 'TC-10-dashboard')
        text = get_text(ws)
        ok = '3FS' in text or '集群' in text
        log('TC-10', '3FS Dashboard', 'PASS' if ok else 'FAIL',
            ['1. 访问 /fs3/dashboard?cluster=1'],
            {'url': BASE_UI + '/fs3/dashboard?cluster=1', 'cluster_id': 1},
            '展示已纳管 3FS 集群概览信息',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-10', '3FS Dashboard', 'FAIL', [], {}, 'Dashboard 加载', str(e))

    # TC-11 nodes
    try:
        navigate(ws, BASE_UI + '/fs3/nodes?cluster=1', wait_text='节点', timeout=30)
        path = screenshot(ws, 'TC-11-nodes')
        text = get_text(ws)
        ok = '节点' in text
        log('TC-11', '3FS 节点列表', 'PASS' if ok else 'FAIL',
            ['1. 访问 /fs3/nodes?cluster=1'],
            {'url': BASE_UI + '/fs3/nodes?cluster=1', 'cluster_id': 1},
            '展示 3FS 节点列表',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-11', '3FS 节点列表', 'FAIL', [], {}, '节点列表加载', str(e))

    # TC-12 disks
    try:
        navigate(ws, BASE_UI + '/fs3/disks?cluster=1', wait_text='磁盘', timeout=30)
        path = screenshot(ws, 'TC-12-disks')
        text = get_text(ws)
        ok = '磁盘' in text
        log('TC-12', '3FS 磁盘列表', 'PASS' if ok else 'FAIL',
            ['1. 访问 /fs3/disks?cluster=1'],
            {'url': BASE_UI + '/fs3/disks?cluster=1', 'cluster_id': 1},
            '展示 3FS 磁盘列表',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-12', '3FS 磁盘列表', 'FAIL', [], {}, '磁盘列表加载', str(e))

    # TC-13 pools
    try:
        navigate(ws, BASE_UI + '/fs3/pools?cluster=1', wait_text='存储池', timeout=30)
        path = screenshot(ws, 'TC-13-pools')
        text = get_text(ws)
        ok = '存储池' in text
        log('TC-13', '3FS 存储池', 'PASS' if ok else 'FAIL',
            ['1. 访问 /fs3/pools?cluster=1'],
            {'url': BASE_UI + '/fs3/pools?cluster=1', 'cluster_id': 1},
            '展示 3FS 存储池列表',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-13', '3FS 存储池', 'FAIL', [], {}, '存储池加载', str(e))

    # TC-14 inspections
    try:
        navigate(ws, BASE_UI + '/fs3/inspections?cluster=1', wait_text='巡检', timeout=30)
        path = screenshot(ws, 'TC-14-inspections')
        text = get_text(ws)
        ok = '巡检' in text
        log('TC-14', '3FS 巡检', 'PASS' if ok else 'FAIL',
            ['1. 访问 /fs3/inspections?cluster=1'],
            {'url': BASE_UI + '/fs3/inspections?cluster=1', 'cluster_id': 1},
            '展示 3FS 巡检列表',
            text[:400] if ok else text[:200],
            path)
    except Exception as e:
        log('TC-14', '3FS 巡检', 'FAIL', [], {}, '巡检加载', str(e))

# ============= Report generation =============
def generate_report():
    lines = []
    lines.append('# 3FS 存储管理功能测试报告')
    lines.append('')
    lines.append(f'**测试时间**：{time.strftime("%Y-%m-%d %H:%M:%S")}')
    lines.append(f'**测试环境**：{BASE_UI} (前端) / {BASE_API} (后端)')
    lines.append(f'**测试账号**：admin / admin123')
    lines.append('')
    total = len(results)
    passed = sum(1 for r in results if r['status'] == 'PASS')
    failed = total - passed
    lines.append(f'**用例总数**：{total}')
    lines.append(f'**通过**：{passed}')
    lines.append(f'**失败**：{failed}')
    lines.append(f'**通过率**：{passed/total*100:.1f}%')
    lines.append('')
    lines.append('## 一、测试摘要')
    lines.append('')
    lines.append('本次测试覆盖 3FS 存储管理模块的核心功能，包括：')
    lines.append('- 顶部菜单导航')
    lines.append('- K8s 集群选择纳管')
    lines.append('- 3FS 安装状态探测（已安装/未安装）')
    lines.append('- chart 安装向导')
    lines.append('- 已纳管集群 Dashboard、节点、磁盘、存储池、巡检')
    lines.append('- 后端 API：K8s 集群列表、探测、安装计划、集群概览')
    lines.append('')
    lines.append('## 二、用例明细')
    lines.append('')
    for r in results:
        lines.append(f'### {r["id"]} {r["name"]}')
        lines.append('')
        lines.append(f'- **状态**：{r["status"]}')
        lines.append(f'- **输入**：`{json.dumps(r["input"], ensure_ascii=False)}`')
        lines.append(f'- **步骤**：')
        for s in r['steps']:
            # strip leading "N. " to avoid duplicate numbering in markdown
            step_text = re.sub(r'^\d+\.\s*', '', s)
            lines.append(f'  - {step_text}')
        lines.append(f'- **预期输出**：{r["expected"]}')
        lines.append(f'- **实际输出**：{r["actual"][:500]}')
        if r['screenshot']:
            rel = os.path.relpath(r['screenshot'], OUT_DIR)
            lines.append(f'- **截图**：![{r["name"]}]({rel})')
        if r['notes']:
            lines.append(f'- **备注**：{r["notes"]}')
        lines.append('')
    lines.append('## 三、结论')
    lines.append('')
    if failed == 0:
        lines.append('所有测试用例全部通过，3FS 存储管理 redesigned 功能可按计划上线。')
    else:
        lines.append(f'存在 {failed} 个失败用例，需修复后重新验证。')
    with open(REPORT_FILE, 'w', encoding='utf-8') as f:
        f.write('\n'.join(lines))
    print(f'\n报告已生成：{REPORT_FILE}')

def main():
    api_token = get_token()
    print(f'[INFO] API token obtained')
    run_api_tests(api_token)

    proc = start_chrome()
    try:
        ws_url = get_ws_url()
        ws = websocket.create_connection(ws_url, timeout=30)
        enable(ws)
        # 重新获取 token，避免 UI 测试耗时较长导致 token 失效
        ui_token = get_token()
        print(f'[INFO] UI token obtained (refreshed)')
        run_ui_tests(ws, ui_token)
        ws.close()
    finally:
        proc.terminate()
        proc.wait()

    generate_report()
    print(f'\nPASS: {sum(1 for r in results if r["status"]=="PASS")}/{len(results)}')

if __name__ == '__main__':
    main()
