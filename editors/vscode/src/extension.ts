import * as vscode from 'vscode';

let currentSessionId: string | undefined;
let outputChannel: vscode.OutputChannel;

export function activate(context: vscode.ExtensionContext) {
	outputChannel = vscode.window.createOutputChannel('DiskovaAI');
	outputChannel.show(true);

	const serverUrl = vscode.workspace.getConfiguration('diskovaai').get<string>('serverUrl', 'http://localhost:4096');
	const apiKey = vscode.workspace.getConfiguration('diskovaai').get<string>('apiKey', '');

	const headers: Record<string, string> = { 'Content-Type': 'application/json' };
	if (apiKey) headers['Authorization'] = 'Bearer ' + apiKey;

	async function api(path: string, body?: unknown): Promise<any> {
		const res = await fetch(serverUrl + path, {
			method: body ? 'POST' : 'GET',
			headers,
			body: body ? JSON.stringify(body) : undefined,
		});
		if (!res.ok) throw new Error(await res.text());
		return res.json();
	}

	async function ensureSession(): Promise<string> {
		if (currentSessionId) return currentSessionId;
		const sessions: any[] = await api('/sessions');
		if (sessions.length > 0) {
			currentSessionId = sessions[0].id as string;
			return currentSessionId;
		}
		const agentId = vscode.workspace.getConfiguration('diskovaai').get<string>('defaultAgent', 'build') || 'build';
		const project = (vscode.workspace.workspaceFolders && vscode.workspace.workspaceFolders[0]) ? vscode.workspace.workspaceFolders[0].uri.fsPath : '.';
		const sess = await api('/sessions', { agent_id: agentId, project });
		currentSessionId = sess.id as string;
		return currentSessionId;
	}

	const startSession = vscode.commands.registerCommand('diskovaai.start', async () => {
		try {
			currentSessionId = undefined;
			const sid = await ensureSession();
			vscode.window.showInformationMessage('DiskovaAI session started: ' + sid.slice(0, 8) + '...');
		} catch (e: any) {
			vscode.window.showErrorMessage('DiskovaAI: ' + e.message);
		}
	});

	const openChat = vscode.commands.registerCommand('diskovaai.chat', async () => {
		const panel = vscode.window.createWebviewPanel(
			'diskovaaiChat',
			'DiskovaAI Chat',
			vscode.ViewColumn.Beside,
			{ enableScripts: true }
		);
		panel.webview.html = getChatHtml(serverUrl);

		panel.webview.onDidReceiveMessage(async (msg) => {
			if (msg.type === 'chat') {
				try {
					const sid = await ensureSession();
					const res = await fetch(serverUrl + '/sessions/' + sid + '/chat', {
						method: 'POST',
						headers,
						body: JSON.stringify({ message: msg.text, agent_id: msg.agent }),
					});
					const reader = res.body!.getReader();
					const decoder = new TextDecoder();
					let buf = '';
					while (true) {
						const { done, value } = await reader.read();
						if (done) break;
						buf += decoder.decode(value, { stream: true });
						const parts = buf.split('\n');
						buf = parts.pop() || '';
						for (const p of parts) {
							if (p.startsWith('data: ')) {
								try {
									const data = JSON.parse(p.slice(6));
									panel.webview.postMessage(data);
									if (data.type === 'done') {
										panel.webview.postMessage({ type: 'done' });
									}
								} catch (_) { }
							}
						}
					}
				} catch (e: any) {
					panel.webview.postMessage({ type: 'error', content: e.message });
				}
			}
		});
	});

	const newSession = vscode.commands.registerCommand('diskovaai.newSession', async () => {
		currentSessionId = undefined;
		await ensureSession();
		vscode.window.showInformationMessage('DiskovaAI: new session created');
	});

	const undo = vscode.commands.registerCommand('diskovaai.undo', async () => {
		try {
			const res = await api('/sessions/' + await ensureSession() + '/undo');
			vscode.window.showInformationMessage(res.message || 'Undone');
		} catch (e: any) {
			vscode.window.showErrorMessage(e.message);
		}
	});

	const redo = vscode.commands.registerCommand('diskovaai.redo', async () => {
		try {
			const res = await api('/sessions/' + await ensureSession() + '/redo');
			vscode.window.showInformationMessage(res.message || 'Redone');
		} catch (e: any) {
			vscode.window.showErrorMessage(e.message);
		}
	});

	const showTokens = vscode.commands.registerCommand('diskovaai.tokens', async () => {
		try {
			const res = await api('/tokens');
			vscode.window.showInformationMessage('DiskovaAI total cost: $' + (res.total_cost || 0).toFixed(4));
		} catch (e: any) {
			vscode.window.showErrorMessage(e.message);
		}
	});

	const listSessions = vscode.commands.registerCommand('diskovaai.sessions', async () => {
		try {
			const sessions: any[] = await api('/sessions');
			const items = sessions.map(s => ({
				label: s.agent_id + ' - ' + (s.model || 'default'),
				description: s.id.slice(0, 12),
				detail: new Date(s.created_at).toLocaleString(),
				id: s.id,
			}));
			const picked = await vscode.window.showQuickPick(items, { placeHolder: 'Select a session' });
			if (picked) {
				currentSessionId = picked.id;
				vscode.window.showInformationMessage('Switched to session ' + picked.id.slice(0, 8) + '...');
			}
		} catch (e: any) {
			vscode.window.showErrorMessage(e.message);
		}
	});

	const switchAgent = vscode.commands.registerCommand('diskovaai.switchAgent', async () => {
		try {
			const agents: any[] = await api('/agents');
			const items = agents.map(a => ({
				label: a.name,
				description: a.id,
				detail: a.model + ' (' + a.provider + ')',
				id: a.id,
			}));
			const picked = await vscode.window.showQuickPick(items, { placeHolder: 'Select an agent' });
			if (picked) {
				await vscode.workspace.getConfiguration('diskovaai').update('defaultAgent', picked.id, true);
				vscode.window.showInformationMessage('Switched to ' + picked.label + ' agent');
			}
		} catch (e: any) {
			vscode.window.showErrorMessage(e.message);
		}
	});

	context.subscriptions.push(startSession, openChat, newSession, undo, redo, showTokens, listSessions, switchAgent);

	const statusBarItem = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Right, 100);
	statusBarItem.text = '$(hubot) DiskovaAI';
	statusBarItem.tooltip = 'DiskovaAI - Click to open chat';
	statusBarItem.command = 'diskovaai.chat';
	statusBarItem.show();
	context.subscriptions.push(statusBarItem);
}

function getChatHtml(serverUrl: string): string {
	return `
<!DOCTYPE html>
<html>
<head>
<style>
body { font-family: -apple-system, BlinkMacSystemFont, sans-serif; padding: 8px; display: flex; flex-direction: column; height: 100vh; margin: 0; box-sizing: border-box; }
#messages { flex: 1; overflow-y: auto; margin-bottom: 8px; }
.msg { margin: 4px 0; padding: 6px 10px; border-radius: 6px; font-size: 13px; line-height: 1.4; white-space: pre-wrap; }
.msg.user { background: var(--vscode-textBlockQuote-background); }
.msg.assistant { background: var(--vscode-editor-background); border: 1px solid var(--vscode-widget-border); }
.msg.system { color: var(--vscode-textPreformat-foreground); font-size: 11px; }
.msg.error { color: var(--vscode-errorForeground); }
.msg.tool { color: var(--vscode-textLink-foreground); font-size: 11px; }
#input-row { display: flex; gap: 4px; }
#input { flex: 1; background: var(--vscode-input-background); color: var(--vscode-input-foreground); border: 1px solid var(--vscode-input-border); border-radius: 4px; padding: 6px 8px; font-family: inherit; font-size: 13px; }
button { background: var(--vscode-button-background); color: var(--vscode-button-foreground); border: none; border-radius: 4px; padding: 6px 14px; cursor: pointer; }
button:hover { background: var(--vscode-button-hoverBackground); }
.status { font-size: 11px; color: var(--vscode-descriptionForeground); margin-top: 4px; text-align: center; }
</style>
</head>
<body>
<div id="messages"></div>
<div id="input-row">
  <input id="input" type="text" placeholder="Type a message..." />
  <button id="sendBtn">Send</button>
</div>
<div class="status" id="status"></div>
<script>
const vscode = acquireVsCodeApi();
const msgs = document.getElementById('messages');
const input = document.getElementById('input');
const status = document.getElementById('status');
let assistantEl = null;
let loading = false;

document.getElementById('sendBtn').onclick = send;
input.onkeydown = (e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); send(); } };

function send() {
  if (loading) return;
  const text = input.value.trim();
  if (!text) return;
  input.value = '';
  addMsg('user', text);
  loading = true;
  status.textContent = 'waiting for response...';
  vscode.postMessage({ type: 'chat', text: text, agent: '' });
}

window.addEventListener('message', event => {
  const data = event.data;
  switch (data.type) {
    case 'token':
      if (!assistantEl) { assistantEl = addMsg('assistant', ''); }
      assistantEl.querySelector('.content').textContent += data.content;
      assistantEl.scrollIntoView();
      break;
    case 'tool':
      addMsg('tool', data.name ? JSON.stringify(data.name) : 'running tool...');
      break;
    case 'tool_result':
      addMsg('system', 'tool result: ' + (data.content || '').slice(0, 200));
      break;
    case 'error':
      addMsg('error', data.content);
      loading = false;
      status.textContent = '';
      break;
    case 'done':
      loading = false;
      assistantEl = null;
      status.textContent = '';
      break;
  }
});

function addMsg(role, content) {
  const div = document.createElement('div');
  div.className = 'msg ' + role;
  div.innerHTML = '<div class="content">' + escapeHtml(content) + '</div>';
  msgs.appendChild(div);
  msgs.scrollTop = msgs.scrollHeight;
  return div;
}
function escapeHtml(s) {
  return s.replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
}
</script>
</body>
</html>`;
}

export function deactivate() { }
