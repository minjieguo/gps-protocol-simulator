import { Call, Events } from '/wails/runtime.js';

const server = document.querySelector('#server');
const terminal = document.querySelector('#terminal');
const toggle = document.querySelector('#toggle');
const dialog = document.querySelector('#settings');
const settingsForm = document.querySelector('#settings-form');
const fields = document.querySelector('#fields');
const settingsError = document.querySelector('#settings-error');
const saveButton = document.querySelector('#save');
const settingsButtons = document.querySelectorAll('[data-settings]');
const definitions = {
  registration: [
    ['provinceId', '省域 ID', 'number', 0, 65535],
    ['cityId', '市县域 ID', 'number', 0, 65535],
    ['manufacturerId', '制造商 ID'],
    ['terminalModel', '终端型号'],
    ['terminalId', '终端 ID'],
    ['plateColor', '车牌颜色（数字编码）', 'number', 0, 255],
    ['plateNumber', '车牌号码'],
    ['authCode', '鉴权码'],
  ],
  position: [
    ['interval', '上报间隔（秒）', 'number', 1, 86400],
    ['longitude', '经度（°）', 'number', -180, 180, '0.000001'],
    ['latitude', '纬度（°）', 'number', -90, 90, '0.000001'],
    ['altitude', '高程（米）', 'number', 0, 65535],
    ['speed', '速度（km/h）', 'number', 0, 6553.5, '0.1'],
    ['direction', '方向（°）', 'number', 0, 359],
  ],
  status: [
    ['acc', 'ACC', 'checkbox'], ['positioned', '定位状态', 'checkbox'],
    ['gps', 'GPS 卫星', 'checkbox'], ['beiDou', '北斗卫星', 'checkbox'],
  ],
  additional: [
    ['mileage', '里程（km）', 'number', 0, 429496729.5, '0.1'],
    ['signal', '信号强度', 'number', 0, 100],
    ['satellites', '卫星数', 'number', 0, 99],
  ],
  alarms: [
    ['emergency', '紧急报警', 'checkbox'], ['overspeed', '超速报警', 'checkbox'],
    ['fatigue', '疲劳驾驶', 'checkbox'], ['danger', '危险预警', 'checkbox'],
  ],
};

const api = {
  GetConfig: () => Call.ByName('main.App.GetConfig'),
  SaveConfig: (config) => Call.ByName('main.App.SaveConfig', config),
  Start: () => Call.ByName('main.App.Start'),
  Stop: () => Call.ByName('main.App.Stop'),
  CheckUpdate: () => Call.ByName('main.App.CheckUpdate'),
  ApplyUpdate: () => Call.ByName('main.App.ApplyUpdate'),
};
let config;
let activeSection;
let running = false;
let toggling = false;
let pendingSave = Promise.resolve();

const logTimeFormat = new Intl.DateTimeFormat('zh-CN', {
  hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
});

function log(message) {
  const row = document.createElement('div');
  const time = document.createElement('time');
  const now = new Date();
  time.dateTime = now.toISOString();
  time.textContent = logTimeFormat.format(now);
  const content = document.createElement('span');
  content.textContent = message;
  row.append(time, content);
  terminal.append(row);
  terminal.scrollTop = terminal.scrollHeight;
}

// 串行保存各区块，避免连续修改时用旧配置覆盖其他区块。
function saveSection(section, values) {
  const task = pendingSave.then(async () => {
    const next = { ...config, [section]: values };
    await api.SaveConfig(next);
    config = next;
  });
  pendingSave = task.catch(() => {});
  return task;
}

function readFields(form) {
  return Object.fromEntries(Array.from(form.elements)
    .filter((field) => field.name)
    .map((field) => [field.name, field.type === 'checkbox' ? field.checked :
      field.type === 'number' ? field.valueAsNumber : field.value.trim()]));
}

server.addEventListener('change', async () => {
  if (!config || !server.checkValidity()) return;
  try {
    await saveSection('server', readFields(server));
  } catch (error) {
    log(`保存服务配置失败：${error}`);
  }
});

function setRunning(value) {
  running = value;
  toggle.textContent = value ? '停止' : '启动';
  for (const field of server.querySelectorAll('input, select')) field.disabled = value;
}

server.addEventListener('submit', async (event) => {
  event.preventDefault();
  if (!config || toggling) return;
  const stopping = running;
  toggling = true;
  toggle.disabled = true;
  try {
    if (stopping) {
      await api.Stop();
      return;
    }
    const values = readFields(server);
    setRunning(true);
    await saveSection('server', values);
    await api.Start();
  } catch (error) {
    if (!stopping) setRunning(false);
    log(`${stopping ? '停止' : '启动'}失败：${error}`);
  } finally {
    toggling = false;
    toggle.disabled = false;
  }
});

document.querySelector('#clear').addEventListener('click', () => terminal.replaceChildren());
document.querySelector('#cancel').addEventListener('click', () => dialog.close());
dialog.addEventListener('cancel', (event) => {
  if (saveButton.disabled) event.preventDefault();
});

function customItemsEditor(section) {
  const hex = section === 'additional';
  const reserved = section === 'status' ? [0, 1, 2, 3, 18, 19] : [0, 1, 2, 3];
  const editor = document.createElement('section');
  editor.className = hex ? 'custom-bits custom-hex' : 'custom-bits';
  editor.innerHTML = `
    <div class="custom-bits-heading"><h3>自定义项目</h3><button type="button" class="secondary outline">添加</button></div>
    <div class="custom-bit-row custom-bit-heading" aria-hidden="true"><span>${hex ? 'ID' : '位'}</span><span>${hex ? '值（HEX）' : '值'}</span><span>备注</span><span></span></div>
    <div class="custom-bit-list"></div>`;
  const list = editor.querySelector('.custom-bit-list');
  function addRow({ bit, id, value, note = '' }) {
    const row = document.createElement('div');
    row.className = 'custom-bit-row';
    row.innerHTML = `
      ${hex ? `<label class="hex-id"><span>0x</span><input type="text" pattern="[0-9A-Fa-f]{2}" maxlength="2" required aria-label="ID 的两位十六进制数字"></label>
      <input type="text" pattern="([0-9A-Fa-f]{2}){1,255}" maxlength="510" placeholder="如 01FF" required aria-label="十六进制值">` : `<input type="number" min="0" max="31" step="1" required aria-label="位号">
      <input type="checkbox" class="custom-bit-value" aria-label="置位">`}
      <input type="text" aria-label="备注">
      <button type="button" class="secondary outline" aria-label="删除自定义项目">删除</button>`;
    const [key, valueInput, noteInput, remove] = row.children;
    const keyInput = hex ? key.querySelector('input') : key;
    keyInput.value = hex ? id.slice(2) : bit;
    if (hex) valueInput.value = value;
    else valueInput.checked = value === 1;
    noteInput.value = note;
    remove.addEventListener('click', () => row.remove());
    list.append(row);
    return keyInput;
  }
  for (const item of (hex ? config[section].customItems : config[section].customBits) ?? []) addRow(item);
  editor.querySelector('button').addEventListener('click', () => {
    if (hex) {
      addRow({ id: '0x', value: '' }).focus();
      return;
    }
    const used = new Set([...reserved, ...Array.from(list.children, (row) => row.children[0].valueAsNumber)]);
    const bit = Array.from({ length: 32 }, (_, i) => i).find((i) => !used.has(i));
    settingsError.textContent = bit === undefined ? '没有可用的位号' : '';
    if (bit !== undefined) addRow({ bit, value: 1 }).focus();
  });
  return editor;
}

for (const button of settingsButtons) {
  button.addEventListener('click', () => {
    activeSection = button.dataset.settings;
    document.querySelector('#settings-title').textContent = button.textContent;
    settingsError.textContent = '';
    fields.replaceChildren();
    for (const [name, title, type = 'text', min, max, step = '1'] of definitions[activeSection]) {
      const label = document.createElement('label');
      const input = document.createElement('input');
      input.type = type;
      input.name = name;
      if (type === 'checkbox') {
        input.checked = config[activeSection][name];
        label.className = 'checkbox';
        label.append(input, title);
      } else {
        input.value = config[activeSection][name];
        if (type === 'number') {
          input.required = true;
          input.min = min;
          input.max = max;
          input.step = step;
        }
        label.append(title, input);
      }
      fields.append(label);
    }
    if (['status', 'alarms', 'additional'].includes(activeSection)) {
      fields.append(customItemsEditor(activeSection));
    }
    dialog.showModal();
  });
}

settingsForm.addEventListener('submit', async (event) => {
  event.preventDefault();
  if (saveButton.disabled) return;
  const cancel = document.querySelector('#cancel');
  saveButton.disabled = cancel.disabled = true;
  settingsError.textContent = '';
  try {
    const values = readFields(settingsForm);
    if (activeSection === 'status' || activeSection === 'alarms') {
      values.customBits = Array.from(fields.querySelector('.custom-bit-list').children, (row) => {
        const [bit, value, note] = row.children;
        return { bit: bit.valueAsNumber, value: value.checked ? 1 : 0, note: note.value.trim() };
      });
    }
    if (activeSection === 'additional') {
      values.customItems = Array.from(fields.querySelector('.custom-bit-list').children, (row) => {
        const [id, value, note] = row.children;
        return { id: `0x${id.querySelector('input').value.toUpperCase()}`, value: value.value.toUpperCase(), note: note.value.trim() };
      });
    }
    await saveSection(activeSection, values);
    log(`${document.querySelector('#settings-title').textContent}已保存`);
    dialog.close();
  } catch (error) {
    settingsError.textContent = `保存失败：${error}`;
  } finally {
    saveButton.disabled = cancel.disabled = false;
  }
});

async function checkUpdate() {
  try {
    const release = await api.CheckUpdate();
    if (!release) return;
    const updateDialog = document.querySelector('#update-dialog');
    const apply = document.querySelector('#update-apply');
    const later = document.querySelector('#update-later');
    const status = document.querySelector('#update-status');
    document.querySelector('#update-title').textContent = `发现新版本 ${release.version}`;
    document.querySelector('#update-notes').textContent = release.notes || '暂无更新说明。';
    later.onclick = () => updateDialog.close();
    updateDialog.addEventListener('cancel', (event) => {
      if (apply.disabled) event.preventDefault();
    });
    apply.onclick = async () => {
      apply.disabled = later.disabled = true;
      status.textContent = '正在下载并校验更新，完成后将自动重启…';
      try {
        await api.ApplyUpdate();
      } catch (error) {
        status.textContent = `更新失败：${error}`;
        apply.disabled = later.disabled = false;
      }
    };
    updateDialog.showModal();
  } catch (error) {
    log(`检查更新失败：${error}`);
  }
}

async function init() {
  const controls = [...server.elements, ...settingsButtons];
  for (const field of controls) field.disabled = true;
  try {
    Events.On('jt808:log', ({ data }) => log(data));
    Events.On('jt808:stopped', () => setRunning(false));
    config = await api.GetConfig();
    for (const [name, value] of Object.entries(config.server)) server.elements.namedItem(name).value = value;
    for (const field of controls) field.disabled = false;
    void checkUpdate();
  } catch (error) {
    log(`读取配置失败：${error}`);
  }
}

init();
