const API = '/api';

let studentsCache = [];
let currentTournamentId = null;

function toast(msg) {
    const el = document.getElementById('toast');
    el.textContent = msg;
    el.classList.add('show');
    setTimeout(() => el.classList.remove('show'), 2500);
}

async function api(path, opts) {
    const res = await fetch(API + path, opts);
    const data = await res.json();
    if (!res.ok) {
        throw new Error(data.error || '请求失败');
    }
    return data;
}

function showModal(id) {
    document.getElementById(id).classList.add('active');
}

function hideModal(id) {
    document.getElementById(id).classList.remove('active');
}

function eloChangeHtml(before, after) {
    const diff = after - before;
    if (diff > 0) return `<span class="elo-up">+${diff.toFixed(2)}</span>`;
    if (diff < 0) return `<span class="elo-down">${diff.toFixed(2)}</span>`;
    return `<span class="elo-same">0</span>`;
}

function rankBadgeHtml(i) {
    const cls = i < 3 ? `rank-${i+1}` : 'rank-other';
    return `<span class="rank-badge ${cls}">${i+1}</span>`;
}

function resultLabelHtml(r) {
    if (r === 'white') return '<span class="result-white">白胜</span>';
    if (r === 'black') return '<span class="result-black">黑胜</span>';
    return '<span class="result-draw">平局</span>';
}

function ageGroupLabel(g) {
    const map = { '少儿': '🧒 少儿', '青少年': '🧑 青少年', '成人': '👨 成人', '老年': '👴 老年' };
    return map[g] || g;
}

function studentOptions(selectEl, placeholder) {
    selectEl.innerHTML = placeholder ? `<option value="">${placeholder}</option>` : '';
    studentsCache.forEach(s => {
        selectEl.innerHTML += `<option value="${s.id}">${s.nickname} (${s.elo.toFixed(0)})</option>`;
    });
}

async function loadStudents() {
    studentsCache = await api('/students');
    studentOptions(document.getElementById('m-white'), '选择白方');
    studentOptions(document.getElementById('m-black'), '选择黑方');
    studentOptions(document.getElementById('tr-student'), '选择学员');
    studentOptions(document.getElementById('history-student'), '选择学员');
}

async function loadLeaderboard() {
    const students = await api('/leaderboard');
    const body = document.getElementById('leaderboard-body');
    const empty = document.getElementById('leaderboard-empty');
    if (students.length === 0) {
        body.innerHTML = '';
        empty.style.display = '';
        return;
    }
    empty.style.display = 'none';
    body.innerHTML = students.map((s, i) => `
        <tr>
            <td>${rankBadgeHtml(i)}</td>
            <td>${s.nickname}</td>
            <td><strong>${s.elo.toFixed(0)}</strong></td>
            <td>${ageGroupLabel(s.age_group)}</td>
            <td>${s.join_date}</td>
        </tr>
    `).join('');
}

async function loadStudentsTable() {
    await loadStudents();
    const body = document.getElementById('students-body');
    const empty = document.getElementById('students-empty');
    if (studentsCache.length === 0) {
        body.innerHTML = '';
        empty.style.display = '';
        return;
    }
    empty.style.display = 'none';
    body.innerHTML = studentsCache.map(s => `
        <tr>
            <td>${s.id}</td>
            <td>${s.nickname}</td>
            <td><strong>${s.elo.toFixed(0)}</strong></td>
            <td>${ageGroupLabel(s.age_group)}</td>
            <td>${s.join_date}</td>
            <td><button class="btn btn-sm btn-outline" onclick="viewHistory(${s.id})">ELO历史</button></td>
        </tr>
    `).join('');
}

async function loadMatches() {
    const matches = await api('/matches');
    const body = document.getElementById('matches-body');
    const empty = document.getElementById('matches-empty');
    if (matches.length === 0) {
        body.innerHTML = '';
        empty.style.display = '';
        return;
    }
    empty.style.display = 'none';
    body.innerHTML = matches.map(m => {
        const wName = studentsCache.find(s => s.id === m.white_id)?.nickname || `#${m.white_id}`;
        const bName = studentsCache.find(s => s.id === m.black_id)?.nickname || `#${m.black_id}`;
        return `
        <tr>
            <td>${m.played_at || '-'}</td>
            <td>⬜ ${wName}</td>
            <td>⬛ ${bName}</td>
            <td>${resultLabelHtml(m.result)}</td>
            <td>${wName}: ${m.white_elo_before.toFixed(0)} → ${m.white_elo_after.toFixed(0)} ${eloChangeHtml(m.white_elo_before, m.white_elo_after)}</td>
            <td>${bName}: ${m.black_elo_before.toFixed(0)} → ${m.black_elo_after.toFixed(0)} ${eloChangeHtml(m.black_elo_before, m.black_elo_after)}</td>
        </tr>`;
    }).join('');
}

async function loadTournaments() {
    const tournaments = await api('/tournaments');
    const body = document.getElementById('tournaments-body');
    const empty = document.getElementById('tournaments-empty');
    if (tournaments.length === 0) {
        body.innerHTML = '';
        empty.style.display = '';
        return;
    }
    empty.style.display = 'none';
    body.innerHTML = tournaments.map(t => `
        <tr>
            <td>${t.id}</td>
            <td>${t.name}</td>
            <td>${t.date}</td>
            <td><button class="btn btn-sm btn-outline" onclick="viewTournament(${t.id})">查看详情</button></td>
        </tr>
    `).join('');
}

async function viewTournament(id) {
    currentTournamentId = id;
    const data = await api('/tournaments/' + id);
    const detail = document.getElementById('tournament-detail');
    const title = document.getElementById('tournament-detail-title');
    const body = document.getElementById('tournament-results-body');

    title.textContent = `${data.tournament.name} - ${data.tournament.date}`;
    detail.style.display = '';

    if (data.results.length === 0) {
        body.innerHTML = '<tr><td colspan="3" style="text-align:center;color:#999">暂无成绩记录</td></tr>';
    } else {
        body.innerHTML = data.results.map(r => `
            <tr>
                <td>${r.student_name}</td>
                <td>${r.result}</td>
                <td>${r.elo_before.toFixed(0)} → ${r.elo_after.toFixed(0)} ${eloChangeHtml(r.elo_before, r.elo_after)}</td>
            </tr>
        `).join('');
    }
}

async function viewHistory(studentId) {
    document.getElementById('history-student').value = studentId;
    switchTab('history');
    await loadEloHistory(studentId);
}

async function loadEloHistory(studentId) {
    if (!studentId) return;
    const history = await api('/students/' + studentId + '/elo-history');
    const student = studentsCache.find(s => s.id === parseInt(studentId));
    const chartContainer = document.getElementById('history-chart-container');
    const table = document.getElementById('history-table');
    const body = document.getElementById('history-body');

    if (history.length === 0) {
        chartContainer.style.display = 'none';
        table.style.display = 'none';
        toast('暂无ELO变化记录');
        return;
    }

    chartContainer.style.display = '';
    table.style.display = '';

    body.innerHTML = history.map(h => `
        <tr>
            <td>${h.created_at || '-'}</td>
            <td>${h.old_elo.toFixed(0)}</td>
            <td>${h.new_elo.toFixed(0)}</td>
            <td>${eloChangeHtml(h.old_elo, h.new_elo)}</td>
            <td>${h.change_reason}</td>
        </tr>
    `).join('');

    drawEloChart(history, student?.nickname || '');
}

function drawEloChart(history, name) {
    const canvas = document.getElementById('elo-chart');
    const ctx = canvas.getContext('2d');
    const dpr = window.devicePixelRatio || 1;
    const rect = canvas.getBoundingClientRect();
    canvas.width = rect.width * dpr;
    canvas.height = 400 * dpr;
    canvas.style.height = '400px';
    ctx.scale(dpr, dpr);

    const W = rect.width;
    const H = 400;
    const pad = { top: 40, right: 30, bottom: 50, left: 60 };
    const plotW = W - pad.left - pad.right;
    const plotH = H - pad.top - pad.bottom;

    const elos = [history[0].old_elo, ...history.map(h => h.new_elo)];
    const minElo = Math.min(...elos) - 20;
    const maxElo = Math.max(...elos) + 20;

    ctx.clearRect(0, 0, W, H);
    ctx.fillStyle = '#fafbff';
    ctx.fillRect(0, 0, W, H);

    ctx.strokeStyle = '#e5e7eb';
    ctx.lineWidth = 1;
    const gridLines = 5;
    for (let i = 0; i <= gridLines; i++) {
        const y = pad.top + (plotH / gridLines) * i;
        ctx.beginPath();
        ctx.moveTo(pad.left, y);
        ctx.lineTo(W - pad.right, y);
        ctx.stroke();
        const val = maxElo - ((maxElo - minElo) / gridLines) * i;
        ctx.fillStyle = '#9ca3af';
        ctx.font = '12px sans-serif';
        ctx.textAlign = 'right';
        ctx.fillText(val.toFixed(0), pad.left - 8, y + 4);
    }

    const points = elos.map((elo, i) => ({
        x: pad.left + (plotW / (elos.length - 1)) * i,
        y: pad.top + plotH - ((elo - minElo) / (maxElo - minElo)) * plotH,
        elo
    }));

    const grad = ctx.createLinearGradient(0, pad.top, 0, H - pad.bottom);
    grad.addColorStop(0, 'rgba(15,52,96,0.15)');
    grad.addColorStop(1, 'rgba(15,52,96,0.01)');
    ctx.beginPath();
    ctx.moveTo(points[0].x, H - pad.bottom);
    points.forEach(p => ctx.lineTo(p.x, p.y));
    ctx.lineTo(points[points.length - 1].x, H - pad.bottom);
    ctx.closePath();
    ctx.fillStyle = grad;
    ctx.fill();

    ctx.beginPath();
    ctx.strokeStyle = '#0f3460';
    ctx.lineWidth = 2.5;
    ctx.lineJoin = 'round';
    ctx.lineCap = 'round';
    points.forEach((p, i) => {
        if (i === 0) ctx.moveTo(p.x, p.y);
        else ctx.lineTo(p.x, p.y);
    });
    ctx.stroke();

    points.forEach(p => {
        ctx.beginPath();
        ctx.arc(p.x, p.y, 4, 0, Math.PI * 2);
        ctx.fillStyle = '#0f3460';
        ctx.fill();
        ctx.strokeStyle = '#fff';
        ctx.lineWidth = 2;
        ctx.stroke();
    });

    ctx.fillStyle = '#1a1a2e';
    ctx.font = 'bold 14px sans-serif';
    ctx.textAlign = 'center';
    ctx.fillText(`${name} ELO变化趋势`, W / 2, 24);
}

function switchTab(tabName) {
    document.querySelectorAll('.tab').forEach(t => t.classList.remove('active'));
    document.querySelectorAll('.tab-content').forEach(t => t.classList.remove('active'));
    document.querySelector(`.tab[data-tab="${tabName}"]`).classList.add('active');
    document.getElementById('tab-' + tabName).classList.add('active');

    switch (tabName) {
        case 'leaderboard': loadLeaderboard(); break;
        case 'students': loadStudentsTable(); break;
        case 'matches': loadMatches(); break;
        case 'tournaments': loadTournaments(); break;
    }
}

document.querySelectorAll('.tab').forEach(btn => {
    btn.addEventListener('click', () => switchTab(btn.dataset.tab));
});

document.getElementById('student-form').addEventListener('submit', async e => {
    e.preventDefault();
    const nickname = document.getElementById('s-nickname').value.trim();
    const ageGroup = document.getElementById('s-age-group').value;
    const joinDate = document.getElementById('s-join-date').value;
    if (!nickname || !ageGroup || !joinDate) return;
    try {
        await api('/students', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ nickname, age_group: ageGroup, join_date: joinDate })
        });
        toast('学员添加成功');
        hideModal('student-modal');
        e.target.reset();
        loadStudentsTable();
    } catch (err) {
        toast('添加失败: ' + err.message);
    }
});

document.getElementById('match-form').addEventListener('submit', async e => {
    e.preventDefault();
    const whiteId = parseInt(document.getElementById('m-white').value);
    const blackId = parseInt(document.getElementById('m-black').value);
    const result = document.getElementById('m-result').value;
    if (!whiteId || !blackId) return;
    try {
        await api('/matches', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ white_id: whiteId, black_id: blackId, result })
        });
        toast('对局记录成功，ELO已更新');
        hideModal('match-modal');
        e.target.reset();
        loadStudents();
        loadMatches();
    } catch (err) {
        toast('记录失败: ' + err.message);
    }
});

document.getElementById('tournament-form').addEventListener('submit', async e => {
    e.preventDefault();
    const name = document.getElementById('t-name').value.trim();
    const date = document.getElementById('t-date').value;
    if (!name || !date) return;
    try {
        await api('/tournaments', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ name, date })
        });
        toast('赛事创建成功');
        hideModal('tournament-modal');
        e.target.reset();
        loadTournaments();
    } catch (err) {
        toast('创建失败: ' + err.message);
    }
});

document.getElementById('btn-add-result').addEventListener('click', async () => {
    if (!currentTournamentId) return;
    const studentId = parseInt(document.getElementById('tr-student').value);
    const result = document.getElementById('tr-result').value;
    if (!studentId) return;
    try {
        await api('/tournaments/' + currentTournamentId + '/results', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ student_id: studentId, result })
        });
        toast('成绩添加成功，ELO已更新');
        await loadStudents();
        viewTournament(currentTournamentId);
    } catch (err) {
        toast('添加失败: ' + err.message);
    }
});

document.getElementById('btn-view-history').addEventListener('click', () => {
    const studentId = document.getElementById('history-student').value;
    if (!studentId) { toast('请先选择学员'); return; }
    loadEloHistory(studentId);
});

document.addEventListener('DOMContentLoaded', () => {
    const today = new Date().toISOString().split('T')[0];
    document.getElementById('s-join-date').value = today;
    document.getElementById('t-date').value = today;
    loadStudentsTable();
    loadLeaderboard();
});
