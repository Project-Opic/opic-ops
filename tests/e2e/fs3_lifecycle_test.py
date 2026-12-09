#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""3FS 存储全生命周期 API 回归测试（2026-12-09 迭代）。

覆盖本次交付的生命周期能力：
  - 集群/节点/目标/链式表/存储池快照接口
  - K8s 扩容任务台账（157 节点加入记录）
  - 存储池销毁安全链：确认名校验、共享 chain table 引用拒绝
  - 存储池销毁全链路演练（自建一次性 chain table + 池 → 销毁 → 元数据/FDB/审计三层验证）

用法：
  python3 fs3_lifecycle_test.py [BASE_API] [OUT_DIR] [--drill]
    BASE_API  默认 http://10.26.8.157:9680
    OUT_DIR   默认 /tmp/fs3_lifecycle_report（写 report.json / report.md）
    --drill   执行 TC-L09 全链路销毁演练（默认只做只读校验与负向用例）

说明：
  - TC-L09 会经 kubectl 在 admin-cli Pod 中创建一次性 chain table（id 97）并注册
    drill 池，随后走平台销毁接口；执行后平台元数据与 FDB key 均被清除。
    mgmtd 内存残留需按 FS3-STORAGE.md 7.1 节 bounce mgmtd Pod，本脚本不自动执行。
  - FDB 校验依赖本机 docker + kubeconfig（仅 157 部署机可用），不可用时标记 SKIP。
"""
import base64
import json
import os
import subprocess
import sys
import time
import urllib.request

BASE_API = sys.argv[1] if len(sys.argv) > 1 and not sys.argv[1].startswith('-') else 'http://10.26.8.157:9680'
OUT_DIR = sys.argv[2] if len(sys.argv) > 2 and not sys.argv[2].startswith('-') else '/tmp/fs3_lifecycle_report'
DO_DRILL = '--drill' in sys.argv

os.makedirs(OUT_DIR, exist_ok=True)
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
try:
    from decode_captcha import decode_svg
except Exception:  # pragma: no cover
    decode_svg = None

KUBECTL = ['docker', 'exec', '-i', 'opic-techbase-app', '/app/bin/kubectl',
           '--kubeconfig', '/run/3fs/kubeconfig', '-n', '3fs']
ADMIN_CLI = ['exec', '-i', 'admin-cli-3fs', '--', 'admin_cli',
             '--cfg=/etc/3fs/admin_cli.toml', '--config.cluster_id=containerized']
FDB_POD = 'fdb-meta-3fs-log-26749'

DRILL_TABLE_ID = 97
DRILL_POOL_NAME = 'drill-pool-l97'

results = []


def log(case_id, name, status, steps, input_data, expected, actual, notes=None):
    results.append({'id': case_id, 'name': name, 'status': status, 'steps': steps,
                    'input': input_data, 'expected': expected, 'actual': actual, 'notes': notes})
    print(f'[{status}] {case_id} {name}')


def api_request(method, path, body=None, token=None):
    url = BASE_API + path
    data = json.dumps(body).encode() if body is not None else None
    headers = {'User-Agent': 'opic-lifecycle-test/1.0'}
    if token:
        headers['Authorization'] = 'Bearer ' + token
    if data:
        headers['Content-Type'] = 'application/json'
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    with urllib.request.urlopen(req, timeout=120) as r:
        return json.load(r)


def get_token():
    if decode_svg is None:
        raise RuntimeError('decode_captcha 不可用，无法自动登录')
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
        time.sleep(1)
    raise RuntimeError('login failed after retries')


def admin_cli(stdin_text):
    """在 admin-cli Pod 中批量执行 admin_cli 命令，返回原始输出。"""
    p = subprocess.run(KUBECTL + ADMIN_CLI, input=stdin_text.encode(),
                       capture_output=True, timeout=180)
    return (p.stdout + p.stderr).decode(errors='replace')


def fdb_key_range_empty(table_id):
    """校验 FDB 中 [CHIT+chr(id), CHIT+chr(id+1)) 区间无 key。不可用时返回 None。"""
    try:
        inner = ('A=$(printf "\\\\x%02x" %d); B=$(printf "\\\\x%02x" %d); '
                 'K1="CHIT$A"; K2="CHIT$B"; '
                 'fdbcli --exec "getrangekeys \\"$K1\\" \\"$K2\\" 5" | od -A n -t x1'
                 % (table_id, table_id + 1))
        b64 = base64.b64encode(inner.encode()).decode()
        p = subprocess.run(KUBECTL + ['exec', '-i', FDB_POD, '--', 'sh', '-c',
                                      'echo %s | base64 -d | sh' % b64],
                           capture_output=True, timeout=120)
        out = p.stdout.decode(errors='replace')
        # 区间为空时 fdbcli 仅回显提示行（不含 0x43 'C' 开头的 key 行）
        return '43 48 49 54' not in out
    except Exception:
        return None


def main():
    token = get_token()
    auth = {'Authorization': 'Bearer ' + token}

    # ---- 只读基线 ----
    try:
        d = api_request('GET', '/api/v1/fs3/clusters/1/overview', token=token)['data']
        s = d.get('summary') or {}
        ok = s.get('health') == 'healthy' and s.get('target_count', 0) >= 168
        log('TC-L01', '集群概览健康', 'PASS' if ok else 'FAIL',
            ['GET /api/v1/fs3/clusters/1/overview'],
            {'fs3_cluster_id': 1}, 'health=healthy, target_count>=168',
            json.dumps({k: s.get(k) for k in ('health', 'target_count', 'node_count', 'pool_count')}, ensure_ascii=False))
    except Exception as e:
        log('TC-L01', '集群概览健康', 'FAIL', [], {}, '返回成功', str(e)[:300])

    try:
        d = api_request('GET', '/api/v1/fs3/clusters/1/nodes', token=token)['data']
        if isinstance(d, dict):
            d = d.get('list') or []
        storage = [n for n in d if n.get('node_type') == 'STORAGE']
        ok = len(storage) >= 4
        log('TC-L02', '节点快照（含 158/157 扩容的 storage 节点）', 'PASS' if ok else 'FAIL',
            ['GET /api/v1/fs3/clusters/1/nodes'],
            {}, 'STORAGE 节点 >= 4',
            'storage_nodes=%d: %s' % (len(storage), ','.join(n.get('hostname', '') for n in storage)))
    except Exception as e:
        log('TC-L02', '节点快照', 'FAIL', [], {}, '返回成功', str(e)[:300])

    try:
        d = api_request('GET', '/api/v1/fs3/clusters/1/targets?page=1&size=200', token=token)['data']
        states = {}
        for t in d['list']:
            states[t.get('public_state')] = states.get(t.get('public_state'), 0) + 1
        ok = states.get('SERVING', 0) >= 168 and 'OFFLINE' not in states
        log('TC-L03', '目标状态（168 全部 SERVING）', 'PASS' if ok else 'FAIL',
            ['GET /api/v1/fs3/clusters/1/targets'],
            {}, 'SERVING>=168 且无 OFFLINE', json.dumps(states))
    except Exception as e:
        log('TC-L03', '目标状态', 'FAIL', [], {}, '返回成功', str(e)[:300])

    try:
        d = api_request('GET', '/api/v1/fs3/clusters/1/chain-tables', token=token)['data']
        ids = sorted({t['chain_table_id'] for t in d})
        ok = 99 not in ids and 97 not in ids
        log('TC-L04', '链式表无演练残留', 'PASS' if ok else 'FAIL',
            ['GET /api/v1/fs3/clusters/1/chain-tables'],
            {}, '快照不含 drill table 97/99', 'tables=%s' % ids)
    except Exception as e:
        log('TC-L04', '链式表无演练残留', 'FAIL', [], {}, '返回成功', str(e)[:300])

    # ---- K8s 扩容台账 ----
    try:
        d = api_request('GET', '/api/v1/k8s/deployments?page=1&size=50', token=token)['data']
        hit = [x for x in d['list'] if x.get('slug') == 'aw-6-157manual09dec']
        ok = bool(hit) and hit[0].get('status') == 'succeeded'
        log('TC-L05', '157 扩容任务台账', 'PASS' if ok else 'FAIL',
            ['GET /api/v1/k8s/deployments'],
            {'slug': 'aw-6-157manual09dec'}, '存在且 status=succeeded',
            json.dumps(hit[0], ensure_ascii=False)[:300] if hit else '未找到记录')
    except Exception as e:
        log('TC-L05', '157 扩容任务台账', 'FAIL', [], {}, '返回成功', str(e)[:300])

    # ---- 存储池快照与元数据对账 ----
    try:
        d = api_request('GET', '/api/v1/fs3/clusters/1/pools?page=1&size=50', token=token)['data']
        bad = [p['name'] for p in d['list'] if int(p.get('replica_count') or 0) != 3]
        ok = d['total'] == 2 and not bad
        log('TC-L06', '存储池元数据对账（2 池，副本数=3）', 'PASS' if ok else 'FAIL',
            ['GET /api/v1/fs3/clusters/1/pools'],
            {}, 'total=2 且全部 replica_count=3',
            json.dumps({p['name']: p['replica_count'] for p in d['list']}, ensure_ascii=False))
    except Exception as e:
        log('TC-L06', '存储池元数据对账', 'FAIL', [], {}, '返回成功', str(e)[:300])

    # ---- 负向：共享 chain table 销毁拒绝（stage-pool 与 sz-bl-kvcache-ha 共用 table 1）----
    try:
        d = api_request('GET', '/api/v1/fs3/clusters/1/pools?page=1&size=50', token=token)['data']
        pool = next(p for p in d['list'] if p['name'] == 'stage-pool')
        r = api_request('POST', '/api/v1/fs3/pools/%d/destroy' % pool['id'],
                        {'confirm_name': 'stage-pool'}, token)
        msg = r['returnInfo']['errorMsg']
        ok = r['returnInfo']['returnCode'] != 'SUC0000' and '引用' in msg
        log('TC-L07', '共享 chain table 销毁拒绝', 'PASS' if ok else 'FAIL',
            ['POST /api/v1/fs3/pools/%d/destroy confirm_name=stage-pool' % pool['id']],
            {'pool': 'stage-pool', 'chain_table_id': 1},
            '拒绝：chain table 仍被其他存储池引用', msg[:200])
    except Exception as e:
        log('TC-L07', '共享 chain table 销毁拒绝', 'FAIL', [], {}, '拒绝并提示引用', str(e)[:300])

    # ---- TC-L09 全链路销毁演练（--drill 时执行）----
    if not DO_DRILL:
        log('TC-L08', '销毁演练（负向确认名）', 'SKIP', [], {}, '拒绝', '未开启 --drill')
        log('TC-L09', '销毁全链路演练', 'SKIP', [], {}, '自建表+池并销毁', '未开启 --drill')
        log('TC-L10', 'FDB key 清除校验', 'SKIP', [], {}, '区间无 key', '未开启 --drill')
    else:
        # 前置清理：上次中断可能残留 drill 池（同名再登记会撞唯一约束）。
        try:
            d = api_request('GET', '/api/v1/fs3/clusters/1/pools?page=1&size=50', token=token)['data']
            for p in d['list']:
                if p['name'] == DRILL_POOL_NAME:
                    api_request('DELETE', '/api/v1/fs3/pools/%d' % p['id'], token=token)
                    print('[CLEANUP] deleted leftover pool id=%s' % p['id'])
        except Exception as e:
            print('[WARN] pre-cleanup failed: %s' % e)

        # 等待 3FS/FDB 稳定窗口（环境 FDB OOM 抖动期间 admin_cli/routing info 会瞬时不可用）。
        stable = False
        for attempt in range(18):
            try:
                out = admin_cli('list-nodes\n')
                fdb = subprocess.run(KUBECTL + ['exec', '-i', FDB_POD, '--', 'fdbcli', '--exec', 'status'],
                                     capture_output=True, timeout=60).stdout.decode(errors='replace')
                if 'HEARTBEAT_CONNECTED' in out and 'Replication health' in fdb and 'Healthy' in fdb:
                    stable = True
                    break
            except Exception:
                pass
            time.sleep(10)
        if not stable:
            log('TC-L08a', '演练前置：等待 3FS/FDB 稳定窗口', 'FAIL', [], {},
                '180s 内 cluster 恢复稳定', '环境持续抖动，请稍后重试')
        else:
            try:
                out = admin_cli('dump-chain-table 3 /tmp/ct_l%d.csv\n' % DRILL_TABLE_ID)
                dump_ok = 'Dump' in out and 'succeeded' in out
                out2 = admin_cli('upload-chain-table %d /tmp/ct_l%d.csv --desc lifecycle-drill\n'
                                 % (DRILL_TABLE_ID, DRILL_TABLE_ID))
                ok = dump_ok and ('Upload ChainTableId(%d)' % DRILL_TABLE_ID in out2)
                log('TC-L08a', '演练前置：创建一次性 chain table %d' % DRILL_TABLE_ID,
                    'PASS' if ok else 'FAIL',
                    ['admin_cli dump-chain-table 3', 'admin_cli upload-chain-table %d' % DRILL_TABLE_ID],
                    {'table_id': DRILL_TABLE_ID}, 'Dump/Upload ... succeeded',
                    (out + out2).strip().splitlines()[-1][:200] if (out + out2).strip() else '(no output)')
            except Exception as e:
                log('TC-L08a', '演练前置：创建 chain table', 'FAIL', [], {}, '上传成功', str(e)[:300])

        pool_id = None
        try:
            r = api_request('POST', '/api/v1/fs3/clusters/1/pools', {
                'name': DRILL_POOL_NAME, 'chain_table_id': DRILL_TABLE_ID,
                'chain_table_version': 1, 'replica_count': 1, 'chain_count': 24,
                'description': 'lifecycle drill'}, token)
            pool_id = r['data']['id']
            log('TC-L08b', '演练前置：登记 drill 池', 'PASS',
                ['POST /api/v1/fs3/clusters/1/pools'],
                {'name': DRILL_POOL_NAME}, '登记成功', 'pool_id=%s' % pool_id)

            r = api_request('POST', '/api/v1/fs3/pools/%d/destroy' % pool_id,
                            {'confirm_name': 'not-the-name'}, token)
            ok = r['returnInfo']['returnCode'] != 'SUC0000'
            log('TC-L08', '销毁演练（负向确认名）', 'PASS' if ok else 'FAIL',
                ['POST destroy confirm_name=not-the-name'],
                {'pool_id': pool_id}, '拒绝：确认名不匹配', r['returnInfo']['errorMsg'][:120])
        except Exception as e:
            log('TC-L08', '销毁演练（负向确认名）', 'FAIL', [], {}, '拒绝', str(e)[:300])

        try:
            r = api_request('POST', '/api/v1/fs3/pools/%d/destroy' % pool_id,
                            {'confirm_name': DRILL_POOL_NAME}, token)
            d = r['data'] or {}
            ok = (r['returnInfo']['returnCode'] == 'SUC0000'
                  and d.get('admin_cli_executed') and 'pod:' in str(d.get('executor'))
                  and 'DROP_CHAIN_TABLE_OK' in str(d.get('admin_cli_output')))
            log('TC-L09', '销毁全链路演练', 'PASS' if ok else 'FAIL',
                ['POST destroy confirm_name=%s' % DRILL_POOL_NAME],
                {'pool_id': pool_id, 'table_id': DRILL_TABLE_ID},
                'success，executor=pod:*，输出含 DROP_CHAIN_TABLE_OK',
                (json.dumps(d, ensure_ascii=False) if ok else
                 'code=%s msg=%s data=%s' % (r['returnInfo']['returnCode'],
                                             r['returnInfo']['errorMsg'], json.dumps(d, ensure_ascii=False)))[:500])
        except Exception as e:
            log('TC-L09', '销毁全链路演练', 'FAIL', [], {}, '成功', str(e)[:300])

        try:
            d = api_request('GET', '/api/v1/fs3/clusters/1/pools?page=1&size=50', token=token)['data']
            gone = all(p['name'] != DRILL_POOL_NAME for p in d['list'])
            empty = fdb_key_range_empty(DRILL_TABLE_ID)
            fdb_note = {True: 'FDB 区间无 key', False: 'FDB 区间仍有 key', None: 'FDB 校验不可用(SKIP)'}[empty]
            ok = gone and empty is not False
            status = 'PASS' if (gone and empty) else ('SKIP' if empty is None and gone else 'FAIL')
            log('TC-L10', 'FDB key 清除校验', status,
                ['GET pools（元数据已删）', 'fdbcli getrangekeys CHIT 区间'],
                {'table_id': DRILL_TABLE_ID}, '池元数据删除且 FDB 区间无 key',
                'pool_gone=%s; %s' % (gone, fdb_note))
        except Exception as e:
            log('TC-L10', 'FDB key 清除校验', 'FAIL', [], {}, '校验完成', str(e)[:300])

    # ---- 汇总输出 ----
    passed = sum(1 for r in results if r['status'] == 'PASS')
    failed = sum(1 for r in results if r['status'] == 'FAIL')
    skipped = sum(1 for r in results if r['status'] == 'SKIP')
    summary = {'total': len(results), 'pass': passed, 'fail': failed, 'skip': skipped, 'cases': results}
    with open(os.path.join(OUT_DIR, 'report.json'), 'w') as f:
        json.dump(summary, f, ensure_ascii=False, indent=2)

    lines = ['# 3FS 存储全生命周期 API 回归测试报告', '',
             '**测试时间**：' + time.strftime('%Y-%m-%d %H:%M:%S'),
             '**测试环境**：%s' % BASE_API,
             '**用例总数**：%d  **通过**：%d  **失败**：%d  **跳过**：%d' % (len(results), passed, failed, skipped), '']
    for r in results:
        lines += ['## %s %s' % (r['id'], r['name']), '',
                  '- **状态**：' + r['status'], '- **步骤**：' + '；'.join(r['steps']),
                  '- **输入**：`' + json.dumps(r['input'], ensure_ascii=False) + '`',
                  '- **预期**：' + r['expected'], '- **实际**：' + str(r['actual'])[:800], '']
    with open(os.path.join(OUT_DIR, 'report.md'), 'w') as f:
        f.write('\n'.join(lines))
    print('\nSUMMARY total=%d pass=%d fail=%d skip=%d -> %s' %
          (len(results), passed, failed, skipped, os.path.join(OUT_DIR, 'report.md')))
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(main())
