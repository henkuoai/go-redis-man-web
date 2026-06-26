// go-redis-man-web 前端逻辑:基于 Alpine.js 的单页应用。
function app() {
  return {
    // ---- 连接 ----
    connections: [],
    active: null,
    currentDB: 0,

    // ---- 视图切换 ----
    tab: 'dashboard',
    tabs: [
      { id: 'dashboard', label: '仪表盘', on: () => window._app && window._app.loadStats() },
      { id: 'keys', label: 'Keys', on: () => window._app && window._app.scanKeys(true) },
      { id: 'console', label: '控制台', on: () => {} },
      { id: 'logs', label: '日志', on: () => window._app && window._app.loadLogs() },
    ],

    // ---- Dashboard ----
    stats: null,
    infoSummary: [],
    statCards: [],

    // ---- Keys ----
    keysMatch: '*',
    keysType: '',
    keyRows: [],
    scanCursor: '0',
    canPrev: false,
    selectedKey: '',
    keyDetail: null,
    stringEdit: '',
    memberField: '',
    memberValue: '',
    memberScore: 0,
    memberDir: 'right',

    // ---- Console ----
    cmdInput: '',
    cmdOutput: [],
    cmdHistoryList: [],
    cmdHistoryIdx: -1,

    // ---- Logs ----
    slowlogs: [],
    history: [],

    // ---- 弹窗 ----
    connModal: { show: false, editing: null, form: emptyConn() },
    keyModal: { show: false, form: emptyKey() },
    ttlModal: { show: false, ttl: 0 },

    // ---- Toast ----
    toast: { show: false, ok: true, msg: '' },

    // ===== 初始化 =====
    async init() {
      window._app = this;
      await this.loadConnections();
      // 尝试恢复激活态
      try {
        const r = await api('/api/active');
        if (r.data) {
          this.active = r.data;
          this.currentDB = r.data.db || 0;
          this.loadStats();
        }
      } catch (e) {}
    },

    notify(msg, ok = true) {
      this.toast = { show: true, ok, msg };
      clearTimeout(this._toastTimer);
      this._toastTimer = setTimeout(() => this.toast.show = false, 2500);
    },

    // ===== 连接 =====
    async loadConnections() {
      const r = await api('/api/connections');
      this.connections = r.data || [];
    },
    openConnModal(conn = null) {
      if (conn) {
        this.connModal.editing = conn;
        this.connModal.form = { name: conn.name, addr: conn.addr, username: conn.username, password: conn.password, db: conn.db, tls: conn.tls };
      } else {
        this.connModal.editing = null;
        this.connModal.form = emptyConn();
      }
      this.connModal.show = true;
    },
    async saveConn() {
      const f = this.connModal.form;
      if (!f.name || !f.addr) { this.notify('请填写名称和地址', false); return; }
      try {
        let r;
        if (this.connModal.editing) {
          r = await api('/api/connections/' + this.connModal.editing.id, { method: 'PUT', body: JSON.stringify(f) });
        } else {
          r = await api('/api/connections', { method: 'POST', body: JSON.stringify(f) });
        }
        this.connModal.show = false;
        await this.loadConnections();
        // 保存即尝试激活
        await this.activate(this.connModal.editing ? this.connections.find(c => c.id === this.connModal.editing.id) : r.data);
        this.notify('已保存并连接');
      } catch (e) { this.notify(e.message, false); }
    },
    async delConn(conn) {
      if (!confirm(`确定删除连接「${conn.name}」?`)) return;
      await api('/api/connections/' + conn.id, { method: 'DELETE' });
      if (this.active && this.active.id === conn.id) this.active = null;
      await this.loadConnections();
      this.notify('已删除');
    },
    async activate(conn) {
      try {
        const r = await api('/api/connections/' + conn.id + '/activate', { method: 'POST' });
        this.active = { ...conn, ...r.data };
        this.currentDB = r.data.db || 0;
        this.notify('已连接 ' + conn.name);
        this.resetKeys();
        if (this.tab === 'dashboard') this.loadStats();
        if (this.tab === 'keys') this.scanKeys(true);
      } catch (e) { this.notify('连接失败: ' + e.message, false); }
    },
    async switchDB() {
      try {
        await api('/api/db/' + this.currentDB, { method: 'POST' });
        if (this.active) this.active.db = this.currentDB;
        this.resetKeys();
        this.notify('已切换到 DB' + this.currentDB);
      } catch (e) { this.notify(e.message, false); }
    },

    // ===== Dashboard =====
    async loadStats() {
      if (!this.active) return;
      try {
        const r = await api('/api/stats');
        this.stats = r.data;
        const s = r.data || {};
        this.statCards = [
          { label: 'Redis 版本', value: s.version, sub: s.mode + ' · ' + (s.os || '') },
          { label: '运行时长', value: fmtUptime(s.uptimeSeconds), sub: '秒' },
          { label: '键数量(DBSize)', value: s.dbSize, sub: '当前库' },
          { label: '已用内存', value: s.usedMemory, sub: '峰值 ' + s.usedMemoryPeak },
          { label: '最大内存', value: s.maxMemory, sub: s.memPolicy },
          { label: '连接客户端', value: s.connectedClients, sub: '阻塞 ' + s.blockedClients },
          { label: '角色', value: s.role, sub: '' },
          { label: 'Keyspace', value: Object.keys(s.keyspace || {}).length + ' 个库', sub: '' },
        ];
        const secs = s.sections || {};
        const server = secs.server || {};
        this.infoSummary = [
          { k: 'redis_version', v: server.redis_version },
          { k: 'redis_mode', v: server.redis_mode },
          { k: 'os', v: server.os },
          { k: 'process_id', v: server.process_id },
          { k: 'tcp_port', v: server.tcp_port },
          { k: 'uptime_in_days', v: server.uptime_in_days },
          { k: 'connected_clients', v: (secs.clients || {}).connected_clients },
          { k: 'used_memory_human', v: (secs.memory || {}).used_memory_human },
          { k: 'maxmemory_human', v: (secs.memory || {}).maxmemory_human },
          { k: 'maxmemory_policy', v: (secs.memory || {}).maxmemory_policy },
          { k: 'total_connections_received', v: (secs.stats || {}).total_connections_received },
          { k: 'total_commands_processed', v: (secs.stats || {}).total_commands_processed },
          { k: 'instantaneous_ops_per_sec', v: (secs.stats || {}).instantaneous_ops_per_sec },
          { k: 'role', v: (secs.replication || {}).role },
        ];
      } catch (e) { this.notify(e.message, false); }
    },

    // ===== Keys =====
    resetKeys() {
      this.keyRows = []; this.scanCursor = '0'; this.canPrev = false;
      this.selectedKey = ''; this.keyDetail = null;
    },
    async scanKeys(reset = false, more = false) {
      if (!this.active) return;
      if (reset || more) {
        if (reset) { this.scanCursor = '0'; this.keyRows = []; this.canPrev = false; }
        try {
          const match = this.keysMatch || '*';
          const r = await api(`/api/keys?cursor=${this.scanCursor}&match=${encodeURIComponent(match)}&count=100&type=${this.keysType}`);
          const data = r.data || { cursor: '0', keys: [] };
          this.scanCursor = String(data.cursor);
          this.keyRows = reset ? data.keys : this.keyRows.concat(data.keys);
          // 仍有更多可加载(scan 游标非 0)
        } catch (e) { this.notify(e.message, false); }
      }
    },
    async loadKey(key) {
      this.selectedKey = key;
      try {
        const r = await api('/api/key?key=' + encodeURIComponent(key));
        this.keyDetail = r.data;
        if (r.data.type === 'string') this.stringEdit = r.data.value || '';
        this.memberField = ''; this.memberValue = ''; this.memberScore = 0; this.memberDir = 'right';
      } catch (e) { this.notify(e.message, false); }
    },
    async saveString() {
      if (!this.keyDetail) return;
      await api('/api/command', { method: 'POST', body: JSON.stringify({ command: `SET ${quote(this.keyDetail.key)} ${quote(this.stringEdit)}` }) });
      this.notify('已保存');
      this.loadKey(this.keyDetail.key);
      this.scanKeys(true);
    },
    async addMember() {
      if (!this.keyDetail || !this.memberValue) { this.notify('请输入值', false); return; }
      const body = { value: this.memberValue, dir: this.memberDir, score: this.memberScore, field: this.memberField };
      try {
        await api('/api/key/member?key=' + encodeURIComponent(this.keyDetail.key), { method: 'POST', body: JSON.stringify(body) });
        this.memberValue = ''; this.memberField = ''; this.memberScore = 0;
        this.loadKey(this.keyDetail.key);
        this.scanKeys(true);
        this.notify('已添加');
      } catch (e) { this.notify(e.message, false); }
    },
    async delMember(field, value) {
      if (!this.keyDetail) return;
      if (!confirm('确定删除该成员?')) return;
      const body = { value: value || '', field };
      await api('/api/key/member?key=' + encodeURIComponent(this.keyDetail.key), { method: 'DELETE', body: JSON.stringify(body) });
      this.loadKey(this.keyDetail.key);
      this.scanKeys(true);
      this.notify('已删除');
    },
    async delKey(key) {
      if (!confirm(`确定删除键「${key}」?此操作不可恢复。`)) return;
      await api('/api/key?key=' + encodeURIComponent(key), { method: 'DELETE' });
      this.keyDetail = null; this.selectedKey = '';
      this.scanKeys(true);
      this.notify('已删除');
    },
    openTTLModal() { this.ttlModal.ttl = this.keyDetail ? (this.keyDetail.ttl > 0 ? this.keyDetail.ttl : 0) : 0; this.ttlModal.show = true; },
    async saveTTL() {
      await api('/api/key/ttl?key=' + encodeURIComponent(this.keyDetail.key), { method: 'POST', body: JSON.stringify({ ttl: this.ttlModal.ttl }) });
      this.ttlModal.show = false;
      this.loadKey(this.keyDetail.key);
      this.notify('TTL 已更新');
    },
    openKeyModal() { this.keyModal.form = emptyKey(); this.keyModal.show = true; },
    async createKey() {
      const f = this.keyModal.form;
      if (!f.key) { this.notify('请填写键名', false); return; }
      const value = parseKeyValue(f.type, f.valueRaw);
      try {
        await api('/api/keys', { method: 'POST', body: JSON.stringify({ key: f.key, type: f.type, value, ttl: f.ttl }) });
        this.keyModal.show = false;
        this.scanKeys(true);
        this.loadKey(f.key);
        this.notify('已创建');
      } catch (e) { this.notify(e.message, false); }
    },

    // ===== Console =====
    async runCommand() {
      const cmd = this.cmdInput.trim();
      if (!cmd) return;
      // 危险命令二次确认(确认前不动历史与输入,便于改命令)
      if (/flushall|flushdb/i.test(cmd) && !confirm(`将执行危险命令「${cmd}」,确认?`)) return;
      this.cmdHistoryList.unshift(cmd);
      this.cmdHistoryIdx = -1;
      this.cmdInput = '';
      try {
        const r = await api('/api/command', { method: 'POST', body: JSON.stringify({ command: cmd }) });
        const d = r.data || {};
        this.cmdOutput.push({ cmd, ok: d.type !== 'error', out: formatResult(d) });
      } catch (e) {
        this.cmdOutput.push({ cmd, ok: false, out: e.message });
      }
    },
    cmdHistoryUp() {
      if (this.cmdHistoryList.length === 0) return;
      this.cmdHistoryIdx = Math.min(this.cmdHistoryIdx + 1, this.cmdHistoryList.length - 1);
      this.cmdInput = this.cmdHistoryList[this.cmdHistoryIdx] || '';
    },
    cmdHistoryDown() {
      this.cmdHistoryIdx = Math.max(this.cmdHistoryIdx - 1, -1);
      this.cmdInput = this.cmdHistoryIdx >= 0 ? this.cmdHistoryList[this.cmdHistoryIdx] : '';
    },

    // ===== Logs =====
    async loadLogs() { this.loadSlowlog(); this.loadHistory(); },
    async loadSlowlog() {
      try { const r = await api('/api/slowlog?count=128'); this.slowlogs = r.data || []; }
      catch (e) { this.notify(e.message, false); }
    },
    async resetSlowlog() {
      if (!confirm('确定清空 Redis 慢日志?')) return;
      await api('/api/slowlog', { method: 'DELETE' });
      this.loadSlowlog(); this.notify('已清空');
    },
    async loadHistory() {
      try { const r = await api('/api/history'); this.history = r.data || []; }
      catch (e) { this.notify(e.message, false); }
    },
    async clearHistory() {
      if (!confirm('确定清空本地命令历史?')) return;
      await api('/api/history', { method: 'DELETE' });
      this.loadHistory(); this.notify('已清空');
    },
    rerun(cmd) { this.tab = 'console'; this.cmdInput = cmd; },

    // ===== 辅助 =====
    typeColor(t) {
      return ({
        string: 'bg-blue-100 text-blue-700', list: 'bg-green-100 text-green-700',
        hash: 'bg-purple-100 text-purple-700', set: 'bg-amber-100 text-amber-700',
        zset: 'bg-pink-100 text-pink-700', stream: 'bg-slate-200 text-slate-700',
      })[t] || 'bg-slate-100 text-slate-600';
    },
    ttlText(t) {
      if (t === -1) return '∞'; if (t === -2) return '—';
      return t > 0 ? t + 's' : '∞';
    },
    fmtTime(s) { return fmtTime(s); },
    valueHint(t) {
      return ({ string: '直接文本', list: '一行一个元素', hash: '字段=值 一行一个', set: '一行一个元素', zset: '成员|分数 一行一个' })[t] || '';
    },
  };
}

// ============ 工具函数 ============

// 统一 API 调用,返回 {code,msg,data},非 0 抛错。
async function api(url, opts = {}) {
  const res = await fetch(url, { headers: { 'Content-Type': 'application/json' }, ...opts });
  let body;
  try { body = await res.json(); } catch (e) { throw new Error(`HTTP ${res.status}`); }
  if (!res.ok || body.code !== 0) {
    throw new Error(body.msg || `HTTP ${res.status}`);
  }
  return body;
}

function emptyConn() { return { name: '', addr: '127.0.0.1:6379', username: '', password: '', db: 0, tls: false }; }
function emptyKey() { return { key: '', type: 'string', ttl: 0, valueRaw: '' }; }

function fmtTime(s) {
  if (!s) return '';
  const d = new Date(s);
  return d.toLocaleString('zh-CN', { hour12: false });
}

function fmtUptime(sec) {
  if (!sec && sec !== 0) return '—';
  const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}

function formatResult(d) {
  if (d.type === 'nil') return '(nil)';
  if (d.type === 'array') {
    const arr = d.result || [];
    if (arr.length === 0) return '(empty array)';
    return arr.map((v, i) => `${i + 1}) ${fmtVal(v)}`).join('\n');
  }
  return fmtVal(d.result);
}
function fmtVal(v) {
  if (v === null || v === undefined) return '(nil)';
  if (typeof v === 'object') return JSON.stringify(v);
  return String(v);
}

function quote(s) {
  // 给命令参数加引号,内部单引号转义
  return "'" + String(s).replace(/'/g, "'\\''") + "'";
}

// 把新键表单的原始文本解析为对应类型的结构化值。
function parseKeyValue(type, raw) {
  const lines = (raw || '').split('\n').map(l => l.trim()).filter(l => l !== '');
  switch (type) {
    case 'string': return raw;
    case 'list': case 'set': return lines;
    case 'hash':
      const m = {};
      lines.forEach(l => { const i = l.indexOf('='); if (i > 0) m[l.slice(0, i).trim()] = l.slice(i + 1).trim(); });
      return m;
    case 'zset':
      return lines.map(l => {
        const i = l.lastIndexOf('|');
        if (i < 0) return { member: l.trim(), score: 0 };
        return { member: l.slice(0, i).trim(), score: parseFloat(l.slice(i + 1)) || 0 };
      });
  }
  return raw;
}
