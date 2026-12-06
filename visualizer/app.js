'use strict';
const $ = (id) => document.getElementById(id);
let token = '', connected = false, busy = false, latest = null, previous = new Map(), epoch = 0;
const notice = (message, kind = '') => { $('notice').textContent = message; $('notice').className = kind; };
const addEvent = (message, at) => {
 const item = document.createElement('li'), time = document.createElement('time'), text = document.createElement('span');
 time.dateTime = at.toISOString(); time.textContent = at.toLocaleTimeString(undefined,{hour12:false}); text.textContent = message;
 item.append(time, text); $('events').prepend(item); while ($('events').children.length > 20) $('events').lastElementChild.remove();
};
function render(data) {
 const members = data.members || [], now = new Date(data.sampled_at), states = members.filter(m => m.state).map(m => m.state);
 $('cluster-name').textContent = states[0]?.cluster_id || 'Cluster unavailable';
 $('sample-time').textContent = `Sampled ${now.toLocaleTimeString()} · automatic refresh ${$('auto-refresh').checked ? 'every 2 seconds' : 'paused'}`;
 const leaders = states.filter(s => s.role === 'leader'), ready = leaders.filter(s => s.ready);
 $('leader').textContent = ready.length === 1 ? `Node ${ready[0].id} · reports ready` : leaders.length ? 'Leadership not confirmed' : 'No leader observed';
 $('membership').textContent = `${members.length} members · quorum ${states[0]?.quorum || Math.floor(members.length / 2) + 1}`;
 $('commit').textContent = states.length ? String(Math.max(...states.map(s => s.commit_index))) : 'Unknown';
 const body = $('members'); body.replaceChildren();
 for (const member of members) {
  const state = member.state, row = document.createElement('tr'), first = document.createElement('td'), address = document.createElement('span');
  first.textContent = `Node ${member.id}`; address.textContent = member.address; address.className = 'member-address'; first.append(address); row.append(first);
  const role = document.createElement('td'), label = document.createElement('span'), dot = document.createElement('span');
  const roleName = state?.role || 'unreachable'; label.className = `role ${roleName}`; dot.className = 'dot'; dot.setAttribute('aria-hidden', 'true'); label.append(dot, document.createTextNode(roleName[0].toUpperCase() + roleName.slice(1))); role.append(label); row.append(role);
  for (const key of ['term','commit_index','last_applied','snapshot_index']) { const cell = document.createElement('td'); cell.className = 'number'; cell.textContent = state ? String(state[key]) : '—'; row.append(cell); }
  const readiness = document.createElement('td'); readiness.textContent = state ? state.error ? 'Failed' : state.ready ? 'Ready' : state.running ? 'Not serving leader reads' : 'Stopped' : 'Not observed'; row.append(readiness); body.append(row);
  const signature = state ? `${state.role}:${state.term}:${state.running}` : 'unreachable';
  if (previous.has(member.id) && previous.get(member.id) !== signature) addEvent(state ? `Node ${member.id} reports ${state.role}, term ${state.term}${state.error ? ' · failed' : ''}.` : `Node ${member.id} is unreachable from this observer.`, now);
  previous.set(member.id, signature);
 }
 $('cluster').hidden = false; $('changes').hidden = false; $('export').disabled = false;
}
async function refresh() {
 if (!connected || busy) return;
 busy = true; const currentEpoch = epoch; $('refresh').disabled = true; $('refresh').setAttribute('aria-busy','true'); $('connect').disabled = true; $('connect').textContent = 'Connecting…';
 try {
  const response = await fetch('/v1/cluster', {headers: token ? {Authorization: `Bearer ${token}`} : {}, cache: 'no-store', signal: AbortSignal.timeout(4000)});
  if (!response.ok) throw new Error(response.status === 401 ? 'Authentication failed. Enter a valid client token and connect again.' : `Cluster request failed (${response.status}). Refresh to retry.`);
  const data = await response.json(); if (currentEpoch !== epoch) return; latest = data; render(data); $('cluster').classList.remove('stale'); document.body.classList.add('connected');
  const unavailable = data.members.filter(m => !m.state).length;
  notice(!data.members.length ? 'Standalone mode has no Raft cluster to inspect.' : unavailable ? `${unavailable} member${unavailable === 1 ? '' : 's'} unreachable from this observer. Check network and process health.` : 'Connected. Member reports are advisory observations.', unavailable ? 'warning' : '');
 } catch (error) {
  if (currentEpoch === epoch) { notice(error.message, 'error'); $('cluster').classList.add('stale'); $('sample-time').textContent = latest ? `Stale · last sample ${new Date(latest.sampled_at).toLocaleTimeString()}` : 'No successful sample'; if (error.message.startsWith('Authentication')) {document.body.classList.remove('connected');token='';connected=false;} }
 } finally { busy = false; $('refresh').disabled = false; $('refresh').removeAttribute('aria-busy'); $('connect').disabled=false; $('connect').textContent='Connect'; }
}
$('connect-form').addEventListener('submit', event => { event.preventDefault(); token = $('token').value.trim(); $('token').value = ''; connected = true; epoch++; addEvent('Connection requested. Waiting for member reports.', new Date()); refresh(); });
$('disconnect').addEventListener('click', () => { token = ''; connected = false; epoch++; latest = null; previous.clear(); document.body.classList.remove('connected'); $('cluster').hidden = true; $('changes').hidden = true; $('events').replaceChildren(); $('export').disabled = true; notice('Disconnected. This tab has cleared its token and sampled data.'); $('token').focus(); });
$('refresh').addEventListener('click', refresh);
$('auto-refresh').addEventListener('change', () => { if (latest && !$('cluster').classList.contains('stale')) $('sample-time').textContent = `Sampled ${new Date(latest.sampled_at).toLocaleTimeString()} · automatic refresh ${$('auto-refresh').checked ? 'every 2 seconds' : 'paused'}`; });
$('export').addEventListener('click', () => { if (!latest) return; const url = URL.createObjectURL(new Blob([JSON.stringify(latest, null, 2)], {type:'application/json'})); const link = document.createElement('a'); link.href = url; link.download = 'beaverkv-status.json'; link.click(); URL.revokeObjectURL(url); });
setInterval(() => { if (connected && $('auto-refresh').checked && !document.hidden) refresh(); }, 2000);
