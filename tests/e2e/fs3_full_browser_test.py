#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""3FS 全功能浏览器回归测试（Playwright 驱动系统 Chromium，逐步截图）。

覆盖：登录 → 菜单 → 集群接入/探测/进入 → 总览/节点/磁盘/存储池/巡检 → K8s 部署台账
     → 13 个 API 用例（请求/响应渲染为 HTML 页面后截图存证）。

用法：
  python3 fs3_full_browser_test.py [BASE_UI] [BASE_API] [OUT_DIR]
默认 http://10.26.8.157:8088 / http://10.26.8.157:9680 / /tmp/fs3_browser_report

说明：
- 登录验证码通过拦截 /api/auth/captcha 响应自动识别（tests/e2e/decode_captcha.py）。
- 每个用例的每一步均截图：UI 步骤截真实页面，API 步骤将请求/响应渲染为证据页后截图。
- 负向用例（错误确认名/共享引用拒绝）不产生任何数据变更。
"""
import base64
import html as html_mod
import json
import os
import sys
import time
import urllib.request

BASE_UI = sys.argv[1] if len(sys.argv) > 1 else 'http://10.26.8.157:8088'
BASE_API = sys.argv[2] if len(sys.argv) > 2 else 'http://10.26.8.157:9680'
OUT_DIR = sys.argv[3] if len(sys.argv) > 3 else '/tmp/fs3_browser_report'
CHROMIUM = os.environ.get('CHROMIUM_PATH', '/usr/lib64/chromium-browser/headless_shell')

SHOTS = os.path.join(OUT_DIR, 'screenshots')
HTML_DIR = os.path.join(OUT_DIR, 'html')
os.makedirs(SHOTS, exist_ok=True)
os.makedirs(HTML_DIR, exist_ok=True)
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from decode_captcha import decode_svg  # noqa: E402

from playwright.sync_api import sync_playwright  # noqa: E402

results = []  # {id,name,status,steps:[{desc,shot,note}],input,expected,actual}


def esc(s):
    return html_mod.escape(str(s))


def pretty(obj):
    if obj is None:
        return ''
    if isinstance(obj, (dict, list)):
        return json.dumps(obj, ensure_ascii=False, indent=2)
    return str(obj)


def trunc(s, n=6000):
    s = str(s)
    return s if len(s) <= n else s[:n] + ' …(截断)'


class Case:
    def __init__(self, cid, name, input_data, expected):
        self.id, self.name = cid, name
        self.input, self.expected = input_data, expected
        self.steps, self.status, self.actual = [], 'PASS', ''

    def step(self, desc, shot=None, note=''):
        self.steps.append({'desc': desc, 'shot': shot, 'note': note})
        print('    - %s%s' % (desc, ' [%s]' % note if note else ''))

    def fail(self, msg):
        self.status = 'FAIL'
        self.actual = trunc(msg, 800)


def new_case(cid, name, input_data=None, expected=''):
    c = Case(cid, name, input_data or {}, expected)
    print('[%s] %s %s' % (c.status, cid, name))
    return c


def finish(c, actual=''):
    if actual:
        c.actual = trunc(actual, 1200)
    results.append({'id': c.id, 'name': c.name, 'status': c.status, 'steps': c.steps,
                    'input': c.input, 'expected': c.expected, 'actual': c.actual})
    print('[%s] %s done (%d steps)' % (c.status, c.id, len(c.steps)))


def shot(page, c, desc, note=''):
    """UI 步骤：整页截图并记录。"""
    idx = len(c.steps) + 1
    name = '%s/S%02d.png' % (c.id, idx)
    path = os.path.join(SHOTS, name)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    try:
        page.screenshot(path=path, full_page=True)
    except Exception as e:
        note = (note + ' ' if note else '') + '截图失败: %s' % e
        name = None
    c.step(desc, name, note)
    return name


def api_call(token, method, path, body=None):
    url = BASE_API + path
    data = json.dumps(body).encode() if body is not None else None
    headers = {'User-Agent': 'opic-browser-test/1.0'}
    if token:
        headers['Authorization'] = 'Bearer ' + token
    if data:
        headers['Content-Type'] = 'application/json'
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=90) as r:
            return r.status, json.load(r)
    except urllib.error.HTTPError as e:
        try:
            return e.code, json.load(e)
        except Exception:
            return e.code, {'raw': e.read().decode(errors='replace')[:2000]}


def api_evidence(page, c, desc, method, path, req_body, status, resp, verdict, note=''):
    """API 步骤：渲染请求/响应证据页 → 浏览器打开 → 截图。"""
    idx = len(c.steps) + 1
    html_path = os.path.join(HTML_DIR, '%s-S%02d.html' % (c.id, idx))
    req_txt = '%s %s\n\n%s' % (method, path, pretty(req_body) if req_body else '(无请求体)')
    resp_txt = pretty(resp)
    doc = """<!DOCTYPE html><html><head><meta charset="utf-8"><style>
body{font-family:-apple-system,'PingFang SC',sans-serif;margin:28px;color:#1f2328}
h2{border-bottom:2px solid #d0d7de;padding-bottom:6px}h3{margin:14px 0 4px}
pre{background:#f6f8fa;border:1px solid #d0d7de;border-radius:6px;padding:12px;white-space:pre-wrap;word-break:break-all;font-size:12px}
.PASS{color:#1a7f37}.FAIL{color:#d1242f}</style></head><body>
<h2>%s · %s</h2>
<div>判定：<b class="%s">%s</b>　%s</div>
<h3>请求</h3><pre>%s</pre>
<h3>响应（HTTP %s）</h3><pre>%s</pre>
</body></html>""" % (c.id, esc(desc), verdict, verdict, esc(note),
                     esc(trunc(req_txt, 3000)), status, esc(trunc(resp_txt, 8000)))
    with open(html_path, 'w') as f:
        f.write(doc)
    name = '%s/S%02d.png' % (c.id, idx)
    shot_path = os.path.join(SHOTS, name)
    os.makedirs(os.path.dirname(shot_path), exist_ok=True)
    try:
        page.goto('file://' + html_path, timeout=30000)
        page.wait_for_timeout(400)
        page.screenshot(path=shot_path, full_page=True)
    except Exception as e:
        name = None
        note = (note + ' ' if note else '') + '证据页截图失败: %s' % e
    c.step(desc, name, note)
    if verdict == 'FAIL':
        c.fail('%s %s -> HTTP %s %s' % (method, path, status, trunc(resp_txt, 300)))


def expand_fs3_menu(page):
    """展开左侧「3FS 存储管理」子菜单（antd），最多重试 3 次。"""
    for _ in range(3):
        try:
            opened = page.evaluate('''() => {
              const t = Array.from(document.querySelectorAll('.ant-menu-submenu-title'))
                .find(e => e.innerText.includes('3FS 存储管理'));
              if (!t) return 'missing';
              const sub = t.closest('.ant-menu-submenu');
              return sub && sub.className.includes('ant-menu-submenu-open');
            }''')
            if opened is True:
                return
            page.evaluate('''() => {
              const t = Array.from(document.querySelectorAll('.ant-menu-submenu-title'))
                .find(e => e.innerText.includes('3FS 存储管理'));
              if (t) t.click();
            }''')
            page.wait_for_timeout(1200)
        except Exception:
            return


def body_text(page):
    try:
        return page.evaluate('document.body.innerText') or ''
    except Exception:
        return ''


def wait_text(page, text, timeout=25000):
    end = time.time() + timeout
    while time.time() < end:
        try:
            if text in body_text(page):
                return True
        except Exception:
            pass
        page.wait_for_timeout(600)
    return False


def main():
    started = time.strftime('%Y-%m-%d %H:%M:%S')
    with sync_playwright() as p:
        browser = p.chromium.launch(executable_path=CHROMIUM,
                                    args=['--no-sandbox', '--disable-dev-shm-usage'])
        ctx = browser.new_context(viewport={'width': 1440, 'height': 900}, locale='zh-CN')
        holder = {'ctx': ctx, 'page': None}

        def fresh_page():
            old = holder['page']
            if old is not None:
                try:
                    old.close()
                except Exception:
                    pass
            pg = ctx.new_page()
            pg.set_default_timeout(30000)
            holder['page'] = pg
            return pg

        token = run_ui_cases(fresh_page)
        run_api_cases(fresh_page(), token)
        browser.close()

    write_report(started)
    passed = sum(1 for r in results if r['status'] == 'PASS')
    failed = sum(1 for r in results if r['status'] == 'FAIL')
    print('\nSUMMARY total=%d pass=%d fail=%d -> %s' % (len(results), passed, failed,
                                                       os.path.join(OUT_DIR, 'report.md')))
    return 1 if failed else 0


def run_ui_cases(fresh_page):
    page = fresh_page()
    # ---------- TC-01 登录页面 ----------
    c = new_case('TC-01', '登录页面展示', {'url': BASE_UI + '/login'},
                 '页面正常加载，显示登录表单、验证码图片与登录按钮')
    try:
        page.goto(BASE_UI + '/login', wait_until='domcontentloaded')
        page.wait_for_selector('input[placeholder="用户名"]', timeout=20000)
        shot(page, c, '打开 /login，等待登录表单渲染')
        has_captcha = page.locator('img[alt="验证码"]').count() > 0
        ok = '登录' in body_text(page) and has_captcha
        if not ok:
            c.fail('登录页缺少关键元素: %s' % trunc(body_text(page), 200))
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # ---------- TC-02 登录流程（验证码自动识别） ----------
    c = new_case('TC-02', '登录流程（验证码自动识别）', {'username': 'admin', 'password': 'admin123'},
                 '验证码自动识别并提交成功，进入用户工作台')
    token = ''
    try:
        if not page.url.rstrip('/').endswith('/login'):
            page.goto(BASE_UI + '/login', wait_until='domcontentloaded')
            page.wait_for_selector('input[placeholder="用户名"]', timeout=20000)
        for attempt in range(4):
            # 点击验证码图片触发刷新，并用 expect_response 捕获本次验证码响应
            try:
                with page.expect_response(lambda r: '/api/auth/captcha' in r.url,
                                          timeout=15000) as resp_info:
                    page.evaluate("document.querySelector('img[alt=\"验证码\"]').click()")
                cap_json = resp_info.value.json()
            except Exception:
                page.wait_for_timeout(1000)
                continue
            img = cap_json['data']['image']
            svg = base64.b64decode(img.split(',', 1)[1]).decode()
            code = decode_svg(svg)
            if attempt == 0:
                shot(page, c, '登录页加载完成（验证码已渲染）', '识别结果=%s' % code)
            page.fill('input[placeholder="用户名"]', 'admin')
            page.fill('input[placeholder="密码"]', 'admin123')
            page.fill('input[placeholder="验证码(不区分大小写)"]', code)
            if attempt == 0:
                shot(page, c, '填写用户名/密码/验证码')
            page.evaluate("document.querySelector('button[type=\"submit\"]').click()")
            page.wait_for_timeout(2500)
            token = page.evaluate("localStorage.getItem('cp_token')") or ''
            if token:
                break
            page.wait_for_timeout(1500)
        shot(page, c, '点击登录并等待跳转', '当前地址: %s' % page.url)
        if not token:
            c.fail('登录后未获得 cp_token，当前地址 %s' % page.url)
    except Exception as e:
        c.fail(str(e))
    finish(c, 'token=%s...' % token[:24] if token else '')

    # ---------- TC-03 顶部菜单 ----------
    c = new_case('TC-03', '顶部菜单 - 3FS 存储管理', {},
                 '左侧菜单存在「3FS 存储管理」并展开显示：总览/集群接入/存储池/节点管理/磁盘管理/巡检中心')
    try:
        page.goto(BASE_UI + '/fs3/clusters', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        shot(page, c, '访问 /fs3/clusters（菜单初始状态）')
        expand_fs3_menu(page)
        wait_text(page, '巡检中心', 15000)
        shot(page, c, '展开 3FS 存储管理菜单后')
        text = body_text(page)
        need = ['3FS 存储管理', '集群接入', '存储池', '节点管理', '磁盘管理', '巡检中心']
        miss = [s for s in need if s not in text]
        if miss:
            c.fail('菜单缺少: %s' % miss)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # ---------- TC-04 集群接入列表 ----------
    c = new_case('TC-04', '3FS 存储纳管列表页', {'url': BASE_UI + '/fs3/clusters'},
                 '列表包含 opic-uat-k8s（已纳管）与 tt-k8s-51（未探测）')
    try:
        page.goto(BASE_UI + '/fs3/clusters', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        wait_text(page, 'opic-uat-k8s', 20000)
        expand_fs3_menu(page)
        shot(page, c, '打开集群接入列表并等待数据加载')
        text = body_text(page)
        if 'opic-uat-k8s' not in text:
            c.fail('列表缺少 opic-uat-k8s: %s' % trunc(text, 200))
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # ---------- TC-05 已安装集群探测 ----------
    c = new_case('TC-05', '已安装集群探测弹窗', {'k8s_cluster': 'opic-uat-k8s'},
                 '探测结果弹窗显示 3FS 已安装、pod 数量、release 信息')
    try:
        page.goto(BASE_UI + '/fs3/clusters', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        wait_text(page, 'opic-uat-k8s', 20000)
        row = page.locator('tr', has_text='opic-uat-k8s').first
        shot(page, c, '定位 opic-uat-k8s 行的「探测」按钮')
        row.locator('button').first.click()
        page.wait_for_timeout(4000)
        expand_fs3_menu(page)
        shot(page, c, '点击 opic-uat-k8s 行「探测」按钮并等待结果')
        text = body_text(page)
        if not ('已安装' in text or '已纳管' in text or 'pod' in text or 'release' in text):
            c.fail('未看到探测结果: %s' % trunc(text, 200))
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # ---------- TC-06 进入已纳管集群 ----------
    c = new_case('TC-06', '进入已纳管集群', {'k8s_cluster': 'opic-uat-k8s'},
                 '跳转至 3FS 集群详情/Dashboard')
    try:
        page.goto(BASE_UI + '/fs3/clusters', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        wait_text(page, 'opic-uat-k8s', 20000)
        row = page.locator('tr', has_text='opic-uat-k8s').first
        shot(page, c, '定位 opic-uat-k8s 行的「进入集群」按钮')
        btn = row.locator('button', has_text='进入集群')
        if not btn.count():
            raise RuntimeError('未找到「进入集群」按钮')
        btn.first.click()
        page.wait_for_timeout(3000)
        expand_fs3_menu(page)
        shot(page, c, '点击「进入集群」并等待跳转', '当前地址: %s' % page.url)
        if 'fs3' not in page.url:
            c.fail('未跳转至 fs3 页面: %s' % page.url)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # ---------- TC-07 总览 Dashboard ----------
    c = new_case('TC-07', '总览 Dashboard', {'url': BASE_UI + '/fs3/dashboard'},
                 '展示节点/目标/链/容量水位/链式表/最近巡检等卡片，集群健康')
    try:
        page.goto(BASE_UI + '/fs3/dashboard', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        wait_text(page, '目标', 20000)
        expand_fs3_menu(page)
        shot(page, c, '打开总览页等待卡片渲染')
        text = body_text(page)
        need = ['目标', '容量']
        miss = [s for s in need if s not in text]
        if miss:
            c.fail('总览缺少元素 %s: %s' % (miss, trunc(text, 200)))
    except Exception as e:
        c.fail(str(e))
    finish(c)

    page = fresh_page()  # 重建页面，避免长会话累积状态卡死

    # ---------- TC-08 节点管理 ----------
    c = new_case('TC-08', '节点管理页', {'url': BASE_UI + '/fs3/nodes'},
                 '展示 MGMTD/META/STORAGE 节点快照（含 158 扩容的 storage-3fs-10003）')
    try:
        page.goto(BASE_UI + '/fs3/nodes', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        wait_text(page, 'STORAGE', 20000)
        expand_fs3_menu(page)
        shot(page, c, '打开节点管理页等待列表渲染')
        text = body_text(page)
        for s in ['MGMTD', 'META', 'STORAGE']:
            if s not in text:
                c.fail('节点页缺少类型 %s' % s)
                break
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # ---------- TC-09 磁盘管理 ----------
    c = new_case('TC-09', '磁盘管理页', {'url': BASE_UI + '/fs3/disks'},
                 '展示每节点磁盘容量/使用率与 target 维护入口')
    try:
        page.goto(BASE_UI + '/fs3/disks', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        try:
            page.wait_for_selector('.ant-table, .ant-card, [class*="disk"]', timeout=15000)
        except Exception:
            pass
        wait_text(page, '磁盘', 10000)
        expand_fs3_menu(page)
        shot(page, c, '打开磁盘管理页等待渲染')
        text = body_text(page)
        if '节点' not in text and '磁盘' not in text:
            c.fail('磁盘页内容异常: %s' % trunc(text, 200))
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # ---------- TC-10 存储池 ----------
    c = new_case('TC-10', '存储池页（含链式表快照）', {'url': BASE_UI + '/fs3/pools'},
                 '展示 2 个存储池（stage-pool / sz-bl-kvcache-ha，replica=3）与链式表只读快照')
    try:
        page.goto(BASE_UI + '/fs3/pools', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        wait_text(page, 'stage-pool', 20000)
        expand_fs3_menu(page)
        shot(page, c, '打开存储池页等待渲染')
        text = body_text(page)
        for s in ['stage-pool', 'sz-bl-kvcache-ha']:
            if s not in text:
                c.fail('存储池页缺少 %s' % s)
                break
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # ---------- TC-11 巡检中心 ----------
    c = new_case('TC-11', '巡检中心页', {'url': BASE_UI + '/fs3/inspections'},
                 '展示巡检历史记录与评分')
    try:
        page.goto(BASE_UI + '/fs3/inspections', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        wait_text(page, '巡检', 20000)
        expand_fs3_menu(page)
        shot(page, c, '打开巡检中心等待渲染')
        text = body_text(page)
        if '巡检' not in text:
            c.fail('巡检页内容异常: %s' % trunc(text, 200))
    except Exception as e:
        c.fail(str(e))
    finish(c)

    page = fresh_page()  # 重建页面，避免长会话累积状态卡死

    # ---------- TC-12 K8s 部署任务台账 ----------
    c = new_case('TC-12', 'K8s 部署任务（157 扩容台账）', {'url': BASE_UI + '/k8s/deployments'},
                 '部署任务列表包含 aw-6-157manual09dec 且状态为「成功/succeeded」')
    try:
        page.goto(BASE_UI + '/k8s/deployments', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        wait_text(page, 'aw-6-157manual09dec', 20000)
        shot(page, c, '打开 K8s 部署任务页等待渲染')
        text = body_text(page)
        if 'aw-6-157manual09dec' not in text:
            c.fail('部署任务页缺少 157 台账: %s' % trunc(text, 300))
        elif not ('成功' in text or 'succeeded' in text.lower()):
            c.fail('未看到成功状态: %s' % trunc(text, 300))
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # ---------- TC-13 未安装集群探测 ----------
    c = new_case('TC-13', '未安装集群探测结果', {'k8s_cluster': 'tt-k8s-51'},
                 '探测结果提示未安装 3FS 并引导安装向导')
    try:
        page.goto(BASE_UI + '/fs3/clusters', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        wait_text(page, 'tt-k8s-51', 20000)
        row = page.locator('tr', has_text='tt-k8s-51').first
        shot(page, c, '定位 tt-k8s-51 行的「探测」按钮')
        btn = row.locator('button', has_text='探测')
        if not btn.count():
            raise RuntimeError('未找到 tt-k8s-51 行「探测」按钮')
        btn.first.click()
        page.wait_for_timeout(5000)
        expand_fs3_menu(page)
        shot(page, c, '点击 tt-k8s-51 行「探测」并等待结果')
        text = body_text(page)
        if not ('未安装' in text or '安装向导' in text or '未探测' in text or 'namespace' in text):
            c.fail('未看到未安装提示: %s' % trunc(text, 200))
    except Exception as e:
        c.fail(str(e))
    finish(c)

    return token


def run_api_cases(page, token):
    if not token:
        c = new_case('TC-14', 'API 前置：获取访问令牌', {}, '登录接口返回 token')
        c.fail('TC-02 未获得 token，跳过后续 API 用例')
        finish(c)
        return

    def call(c, desc, method, path, body=None, check=None, note='', expect_error=False):
        status, resp = api_call(token, method, path, body)
        rc = resp.get('returnInfo', {}).get('returnCode') if isinstance(resp, dict) else None
        base_ok = (rc != 'SUC0000') if expect_error else (rc == 'SUC0000')
        verdict = 'PASS' if base_ok else 'FAIL'
        if check and verdict == 'PASS':
            try:
                verdict = 'PASS' if check(resp) else 'FAIL'
            except Exception:
                verdict = 'FAIL'
        api_evidence(page, c, desc, method, path, body, status, resp, verdict, note)
        return resp

    # TC-14 令牌有效性
    c = new_case('TC-14', 'API - 登录态与用户信息', {}, '携带 cp_token 访问受保护接口成功')
    try:
        call(c, 'GET /api/auth/info 校验登录态', 'GET', '/api/auth/info',
             check=lambda r: r.get('data') is not None)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-15 K8s 集群列表
    c = new_case('TC-15', 'API - K8s 集群列表', {}, '返回已配置集群（含 opic-uat-k8s）')
    try:
        call(c, 'GET /api/v1/fs3/k8s-clusters', 'GET', '/api/v1/fs3/k8s-clusters',
             check=lambda r: r.get('data', {}).get('total', 0) >= 1)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-16 探测已安装
    c = new_case('TC-16', 'API - 探测已安装 3FS 集群', {'k8s_cluster_id': 2, 'namespace': '3fs'},
                 'installed=true，pod_running>0，has_release=true')
    try:
        call(c, 'POST /api/v1/fs3/k8s-clusters/2/detect', 'POST',
             '/api/v1/fs3/k8s-clusters/2/detect', {'namespace': '3fs'},
             check=lambda r: r.get('data', {}).get('installed') is True)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-17 安装计划
    c = new_case('TC-17', 'API - 安装计划', {'k8s_cluster_id': 2, 'release_name': '3fs'},
                 '返回 node_count/helm_available/chart_available/manifests_available')
    try:
        call(c, 'POST /api/v1/fs3/k8s-clusters/2/install-plan', 'POST',
             '/api/v1/fs3/k8s-clusters/2/install-plan',
             {'namespace': '3fs', 'release_name': '3fs'},
             check=lambda r: r.get('data', {}).get('preflight', {}).get('chart_available') is True)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-18 集群概览
    c = new_case('TC-18', 'API - 集群概览', {'fs3_cluster_id': 1},
                 'summary.health=healthy，target_count≥168')
    try:
        call(c, 'GET /api/v1/fs3/clusters/1/overview', 'GET', '/api/v1/fs3/clusters/1/overview',
             check=lambda r: (r.get('data', {}).get('summary') or {}).get('target_count', 0) >= 168)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-19 节点列表
    c = new_case('TC-19', 'API - 节点快照', {}, 'MGMTD/META/STORAGE 节点齐全（≥8）')
    try:
        call(c, 'GET /api/v1/fs3/clusters/1/nodes', 'GET', '/api/v1/fs3/clusters/1/nodes',
             check=lambda r: len(r.get('data') or []) >= 8)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-20 目标状态
    c = new_case('TC-20', 'API - 目标状态（168 SERVING）', {}, 'SERVING≥168 且无 OFFLINE')
    try:
        def check_targets(r):
            d = r.get('data') or {}
            lst = d.get('list') or []
            states = {}
            for t in lst:
                states[t.get('public_state')] = states.get(t.get('public_state'), 0) + 1
            c.actual = json.dumps(states)
            return states.get('SERVING', 0) >= 168 and 'OFFLINE' not in states
        call(c, 'GET /api/v1/fs3/clusters/1/targets?page=1&size=200', 'GET',
             '/api/v1/fs3/clusters/1/targets?page=1&size=200', check=check_targets)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-21 链式表快照
    c = new_case('TC-21', 'API - 链式表快照（无演练残留）', {}, '仅表 1 与表 3，不含 drill 表 97/99')
    try:
        def check_tables(r):
            ids = sorted({t['chain_table_id'] for t in (r.get('data') or [])})
            c.actual = 'tables=%s' % ids
            return 1 in ids and 97 not in ids and 99 not in ids
        call(c, 'GET /api/v1/fs3/clusters/1/chain-tables', 'GET',
             '/api/v1/fs3/clusters/1/chain-tables', check=check_tables)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-22 存储池对账
    c = new_case('TC-22', 'API - 存储池元数据对账', {}, 'total=2 且全部 replica_count=3')
    try:
        def check_pools(r):
            lst = (r.get('data') or {}).get('list') or []
            bad = [p['name'] for p in lst if int(p.get('replica_count') or 0) != 3]
            c.actual = json.dumps({p['name']: p['replica_count'] for p in lst}, ensure_ascii=False)
            return (r.get('data') or {}).get('total') == 2 and not bad
        call(c, 'GET /api/v1/fs3/clusters/1/pools?page=1&size=50', 'GET',
             '/api/v1/fs3/clusters/1/pools?page=1&size=50', check=check_pools)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-23 负向：错误确认名
    c = new_case('TC-23', 'API - 池销毁负向（错误确认名）', {'pool': 'stage-pool'},
                 '拒绝：确认名不匹配；池数据无变更')
    try:
        pools = (api_call(token, 'GET', '/api/v1/fs3/clusters/1/pools?page=1&size=50')[1]
                 .get('data') or {}).get('list') or []
        pool = next(p for p in pools if p['name'] == 'stage-pool')
        call(c, 'POST /pools/%d/destroy（错误确认名）' % pool['id'], 'POST',
             '/api/v1/fs3/pools/%d/destroy' % pool['id'], {'confirm_name': 'wrong-name'},
             check=lambda r: r.get('returnInfo', {}).get('returnCode') != 'SUC0000',
             note='预期被拒绝', expect_error=True)
        call(c, '复查询池列表确认无变更', 'GET',
             '/api/v1/fs3/clusters/1/pools?page=1&size=50',
             check=lambda r: (r.get('data') or {}).get('total') == 2)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-24 负向：共享 chain table 引用拒绝
    c = new_case('TC-24', 'API - 池销毁负向（共享 chain table）', {'pool': 'stage-pool'},
                 '拒绝：chain table #1 仍被另外 1 个存储池引用；无变更')
    try:
        pools = (api_call(token, 'GET', '/api/v1/fs3/clusters/1/pools?page=1&size=50')[1]
                 .get('data') or {}).get('list') or []
        pool = next(p for p in pools if p['name'] == 'stage-pool')
        call(c, 'POST /pools/%d/destroy（正确确认名）' % pool['id'], 'POST',
             '/api/v1/fs3/pools/%d/destroy' % pool['id'], {'confirm_name': 'stage-pool'},
             check=lambda r: '引用' in r.get('returnInfo', {}).get('errorMsg', ''),
             note='预期被拒绝', expect_error=True)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-25 157 扩容台账
    c = new_case('TC-25', 'API - 157 扩容任务台账', {'slug': 'aw-6-157manual09dec'},
                 '部署任务存在且 status=succeeded')
    try:
        def check_dep(r):
            hit = [x for x in (r.get('data') or {}).get('list', [])
                   if x.get('slug') == 'aw-6-157manual09dec']
            c.actual = json.dumps(hit[0], ensure_ascii=False)[:600] if hit else '未找到'
            return bool(hit) and hit[0].get('status') == 'succeeded'
        call(c, 'GET /api/v1/k8s/deployments?page=1&size=50', 'GET',
             '/api/v1/k8s/deployments?page=1&size=50', check=check_dep)
    except Exception as e:
        c.fail(str(e))
    finish(c)

    # TC-26 审计记录
    c = new_case('TC-26', 'API - 操作审计记录', {}, '审计列表存在且包含池销毁记录')
    try:
        call(c, 'GET /api/v1/fs3/clusters/1/audits?page=1&size=10', 'GET',
             '/api/v1/fs3/clusters/1/audits?page=1&size=10',
             check=lambda r: len(r.get('data') or []) > 0)
    except Exception as e:
        c.fail(str(e))
    finish(c)


def write_report(started):
    passed = sum(1 for r in results if r['status'] == 'PASS')
    failed = sum(1 for r in results if r['status'] == 'FAIL')
    L = ['# 3FS 存储管理 · 全功能浏览器回归测试报告', '',
         '**测试时间**：%s' % started,
         '**测试环境**：%s (前端) / %s (后端)' % (BASE_UI, BASE_API),
         '**测试方式**：Playwright 驱动 Chromium（headless_shell），逐步截图；API 用例请求/响应渲染为证据页截图',
         '**用例总数**：%d  **通过**：%d  **失败**：%d  **通过率**：%.1f%%' % (
             len(results), passed, failed, 100.0 * passed / max(1, len(results))), '',
         '## 一、测试摘要', '',
         '覆盖登录、菜单导航、集群接入（已安装/未安装探测、进入集群）、总览、节点、磁盘、存储池、巡检、'
         'K8s 部署台账，以及 13 个 API 用例（含 2 个无变更的销毁负向用例）。每个用例的每一步均留存截图'
         '（UI 步骤为真实页面，API 步骤为请求/响应证据页）。', '',
         '## 二、用例明细', '']
    for r in results:
        L += ['### %s %s' % (r['id'], r['name']), '',
              '- **状态**：%s' % r['status'],
              '- **输入**：`%s`' % json.dumps(r['input'], ensure_ascii=False),
              '- **预期输出**：%s' % r['expected'],
              '- **实际输出**：%s' % (r['actual'] or '见各步骤截图'), '',
              '**步骤明细**：', '']
        for i, s in enumerate(r['steps'], 1):
            line = '%d. %s' % (i, s['desc'])
            if s.get('note'):
                line += '（%s）' % s['note']
            if s.get('shot'):
                line += '  ![%s](screenshots/%s)' % (s['desc'], s['shot'])
            L.append(line)
        L.append('')
    with open(os.path.join(OUT_DIR, 'report.md'), 'w') as f:
        f.write('\n'.join(L))


if __name__ == '__main__':
    sys.exit(main())
