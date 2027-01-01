package web

import _ "embed"

//go:embed icon.png
var iconPNG []byte

const indexHTML = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>墨舱 InkDock · Docker 管理</title>
<link rel="manifest" href="__BASE__/manifest.webmanifest">
<meta name="theme-color" content="#e9eff7">
<style>
:root{--blue:#2f7cf6;--blue2:#1f6ae0;--bluebg:#e8f1fe;--orange:#f58a1f;--orange2:#e87a0c;--orangebg:#fff3e2;
--bg:#e9eff7;--card:#fff;--line:#e1e9f3;--line2:#edf2f8;--txt:#1c2733;--mut:#7c8a99;
--red:#e5484d;--red2:#c93a3f;--amber:#e87a0c;--amberbg:#fff3e2;--green:#1f9d55;--greenbg:#e2f5e9;--graybg:#eef2f7;
--shadow:0 1px 2px rgba(31,58,95,.05),0 8px 24px rgba(31,58,95,.06)}
*{box-sizing:border-box}html,body{margin:0;padding:0}
body{font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei","Noto Sans SC",sans-serif;background:linear-gradient(180deg,#e6edf7,#eef3f9 320px);color:var(--txt);font-size:14px;-webkit-font-smoothing:antialiased}
a{color:var(--blue)}
.layout{display:flex;min-height:100vh}
/* 侧边栏：飞牛原生浅色 */
.side{width:228px;flex:none;background:rgba(255,255,255,.72);backdrop-filter:blur(8px);border-right:1px solid var(--line);color:var(--txt);position:sticky;top:0;height:100vh;display:flex;flex-direction:column}
.logo{padding:18px 18px 14px;display:flex;gap:11px;align-items:center}
.logo .seal{width:38px;height:38px;border-radius:11px;background:linear-gradient(145deg,#4a93ff,#1f6ae0);color:#fff;display:flex;align-items:center;justify-content:center;font-size:20px;font-weight:700;flex:none;box-shadow:0 6px 14px rgba(47,124,246,.35)}
.logo b{font-size:19px;letter-spacing:3px;display:block;line-height:1.15}
.logo span{font-size:11px;color:var(--mut);white-space:nowrap}
.nav{padding:8px 12px;flex:1;overflow-y:auto}
.nav .grp{font-size:11px;color:#9fb0c1;padding:14px 12px 5px;letter-spacing:2px}
.nav a{display:flex;align-items:center;gap:10px;color:#41505f;text-decoration:none;padding:9px 12px;border-radius:11px;margin-bottom:2px;font-size:14px;cursor:pointer;transition:background .15s}
.nav a svg{width:17px;height:17px;flex:none;opacity:.8}
.nav a:hover{background:#eaf1fa;color:var(--txt)}
.nav a.on{background:linear-gradient(135deg,#3d8bff,#1f6ae0);color:#fff;box-shadow:0 6px 16px rgba(47,124,246,.35)}
.nav .bdg{margin-left:auto;background:var(--orange);color:#fff;font-size:11px;border-radius:20px;padding:0 7px;line-height:18px;font-weight:700}
.side .foot{padding:14px 20px;font-size:11.5px;color:#9fb0c1;line-height:1.8}
/* 主区 */
.main{flex:1;min-width:0;padding:22px 30px 80px;max-width:1500px;margin:0 auto;width:100%}
.phead{display:flex;align-items:center;gap:14px;flex-wrap:wrap;margin-bottom:16px}
.phead h1{font-size:23px;margin:0}
.phead .sub{color:var(--mut);font-size:13px}
.phead .sp{flex:1}
.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:16px 18px;margin-bottom:14px;box-shadow:var(--shadow)}
.card h2{font-size:15px;margin:0 0 12px}
.btn{display:inline-flex;align-items:center;justify-content:center;gap:6px;background:linear-gradient(135deg,#3d8bff,#1f6ae0);color:#fff;border:1px solid transparent;padding:8px 16px;border-radius:11px;font-size:13.5px;cursor:pointer;white-space:nowrap;box-shadow:0 4px 12px rgba(47,124,246,.25);transition:filter .15s}
.btn:hover{filter:brightness(1.07)}
.btn.red{background:linear-gradient(135deg,#f26060,#d93b40);box-shadow:0 4px 12px rgba(229,72,77,.25)}
.btn.teal{background:linear-gradient(135deg,#3d8bff,#1f6ae0)}
.btn.amber{background:linear-gradient(135deg,#ffa03d,#f07d0a);box-shadow:0 4px 12px rgba(245,138,31,.3)}
.btn.amberlight{background:#fff7ec;color:var(--orange2);border-color:#ffd9ae;box-shadow:none}
.btn.amberlight:hover{background:#ffefdb;filter:none}
.btn.ghost{background:#fff;color:#41505f;border-color:#d7e1ee;box-shadow:none}
.btn.ghost:hover{background:#f2f7fd;filter:none}
.btn:disabled{opacity:.45;cursor:not-allowed}
input,select,textarea{padding:8px 12px;border:1px solid #d7e1ee;border-radius:11px;background:#fff;font-size:13.5px;font-family:inherit;color:var(--txt)}
input:focus,select:focus,textarea:focus{outline:2px solid rgba(47,124,246,.3);border-color:var(--blue)}
textarea{width:100%;font-family:ui-monospace,Menlo,Consolas,monospace;font-size:12.5px;line-height:1.6}
label{font-size:13px;color:#41505f;display:block;margin:12px 0 5px;font-weight:600}
.row{display:flex;gap:9px;align-items:center;flex-wrap:wrap}
.toolbar{display:flex;gap:9px;align-items:center;flex-wrap:wrap;margin-bottom:12px}
.toolbar .sp{flex:1}
.chips{display:flex;gap:7px;flex-wrap:wrap}
.chip{border:1px solid #d7e1ee;background:#fff;border-radius:20px;padding:6px 14px;font-size:13px;cursor:pointer;color:#41505f}
.chip.on{background:linear-gradient(135deg,#3d8bff,#1f6ae0);color:#fff;border-color:transparent;box-shadow:0 4px 12px rgba(47,124,246,.3)}
.chip .n{opacity:.8;font-size:12px;margin-left:4px}
.tag{display:inline-flex;align-items:center;gap:5px;background:var(--graybg);border-radius:20px;padding:2px 9px;font-size:12px;color:#64748a;white-space:nowrap}
.tag.ok{background:var(--greenbg);color:var(--green)}
.tag.bad{background:#fdecec;color:var(--red2)}
.tag.pause{background:var(--amberbg);color:var(--orange2)}
.tag.upd{background:linear-gradient(135deg,#ffa03d,#f07d0a);color:#fff;font-weight:700}
.tag.notapp{background:linear-gradient(135deg,#3d8bff,#1f6ae0);color:#fff;font-weight:700}
td.c-state{white-space:normal;line-height:1.9}
.dot{width:8px;height:8px;border-radius:50%;flex:none;display:inline-block}
.dot.run{background:#22b45e;box-shadow:0 0 0 3px rgba(34,180,94,.16)}
.dot.stop{background:#b9c6d4}.dot.pause{background:#f5a623}.dot.bad{background:var(--red)}
.dot.inuse{background:var(--blue);box-shadow:0 0 0 3px rgba(47,124,246,.16)}.dot.unused{background:#c3cedb}
.usedline{display:inline-flex;align-items:center;gap:5px}.usedline .dot{width:7px;height:7px}
a.golink{color:var(--amber);font-weight:600;cursor:pointer;text-decoration:none}a.golink:hover{text-decoration:underline}
.mono{font-family:ui-monospace,Menlo,Consolas,monospace;font-size:12px}
.mut{color:var(--mut)}.small{font-size:12px}
.msg{background:var(--greenbg);border:1px solid #b9e4c9;color:#146c3a;padding:11px 15px;border-radius:12px;margin-bottom:13px;line-height:1.7}
.err{background:#fdecec;border:1px solid #f3bcbc;color:#8c2626;padding:13px 16px;border-radius:12px;margin-bottom:13px;line-height:1.75}
.empty{color:var(--mut);padding:30px 20px;text-align:center;line-height:1.9}
.updbanner{display:none}
/* 统计 */
.stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(128px,1fr));gap:12px;margin-bottom:14px}
.stat{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:14px 16px;box-shadow:var(--shadow);cursor:pointer;transition:transform .12s}
.stat:hover{transform:translateY(-1px)}
.stat b{font-size:25px;display:block;line-height:1.15}
.stat span{color:var(--mut);font-size:12.5px}
.stat .ic{float:right;width:20px;height:20px;opacity:.3;color:var(--blue)}
.hero{background:var(--card);border:1px solid var(--line);color:var(--txt);border-radius:18px;padding:20px 22px;margin-bottom:14px;display:flex;gap:22px;align-items:center;flex-wrap:wrap;box-shadow:var(--shadow)}
.hero h2{margin:0 0 5px;font-size:17px}
.hero .mut{color:var(--mut)}
.hero .ring{width:92px;height:92px;border-radius:50%;display:flex;align-items:center;justify-content:center;flex:none}
.hero .ring i{width:70px;height:70px;border-radius:50%;background:#fff;display:flex;flex-direction:column;align-items:center;justify-content:center;font-style:normal}
.hero .ring b{font-size:19px;line-height:1}.hero .ring span{font-size:10.5px;color:var(--mut)}
.dbar{height:8px;background:var(--line2);border-radius:5px;overflow:hidden}
.dbar i{display:block;height:100%;background:linear-gradient(90deg,#3d8bff,#1f6ae0);border-radius:5px}
.dbar i.warn{background:linear-gradient(90deg,#ffa03d,#f07d0a)}
/* 表格：固定列宽、单行截断、统一行高 */
.tblwrap{background:var(--card);border:1px solid var(--line);border-radius:16px;box-shadow:var(--shadow);overflow:hidden}
table{width:100%;border-collapse:collapse;table-layout:fixed;font-size:13.5px}
thead th{text-align:left;color:var(--mut);font-weight:600;font-size:12px;letter-spacing:.5px;padding:11px 12px;background:#f7fafd;border-bottom:1px solid var(--line);white-space:nowrap;overflow:hidden}
tbody td{padding:8px 12px;border-bottom:1px solid var(--line2);vertical-align:middle;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;height:52px}
tbody tr{transition:background .12s}
tbody tr:hover{background:#f5f9ff}
tbody tr:last-child td{border-bottom:none}
tbody tr.hasnotapp{box-shadow:inset 3px 0 0 var(--blue)}
tbody tr.hasupd{box-shadow:inset 3px 0 0 var(--orange)}
tbody tr.upgrading td{background:transparent}
.tag.upgrading{background:var(--orange);color:#fff}
.tag.applying{background:var(--blue);color:#fff}
tbody tr.upgrading .acts .ibtn{opacity:.35;pointer-events:none}
tbody tr.upgrading .acts .ibtn.upd{opacity:1;color:var(--orange)}
tbody tr.upgrading .acts .ibtn.upd svg{animation:upgspin 1s linear infinite}
@keyframes upgspin{to{transform:rotate(360deg)}}
.cellmain{font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.cellsub{font-size:11.5px;color:var(--mut);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;margin-top:1px}
.ports{display:flex;flex-wrap:wrap;align-items:center;gap:4px;max-width:100%}td.c-ports{white-space:normal;height:auto;padding-top:6px;padding-bottom:6px}.ports .pt{white-space:nowrap;flex:none;display:inline-block;background:var(--bluebg);color:var(--blue2);border-radius:7px;padding:2px 8px;font-size:11.5px;margin-right:4px;font-family:ui-monospace,Menlo,monospace}
.resline{display:flex;align-items:center;gap:7px;font-size:12px}
.resline .bar{flex:1;height:5px;background:var(--line2);border-radius:3px;overflow:hidden;min-width:34px}
.resline .bar i{display:block;height:100%;background:linear-gradient(90deg,#3d8bff,#1f6ae0);border-radius:3px}
.resline .bar i.hot{background:var(--red)}
.resline .bar i.warm{background:var(--orange)}
.mstate,.mres{display:none}
.cb-plus{display:none}
/* 图标操作按钮 */
.acts{display:flex;gap:2px;align-items:center;justify-content:flex-end}
.ibtn{width:30px;height:30px;border:none;background:transparent;border-radius:8px;cursor:pointer;color:#64748a;display:inline-flex;align-items:center;justify-content:center;flex:none;padding:0}
.ibtn svg{width:16px;height:16px}
.ibtn:hover{background:var(--bluebg);color:var(--blue2)}
.ibtn.danger:hover{background:#fdecec;color:var(--red)}
.ibtn.upd{color:var(--orange2)}
.ibtn.upd:hover{background:var(--orangebg);color:var(--orange2)}
.ibtn.apply{color:var(--blue2)}
.ibtn.apply:hover{background:var(--bluebg);color:var(--blue2)}
/* 更多菜单 / 弹窗 */
.menu{position:fixed;z-index:200;background:#fff;border:1px solid var(--line);border-radius:13px;box-shadow:0 14px 36px rgba(31,58,95,.18);padding:6px;min-width:168px}
.menu a{display:flex;gap:9px;align-items:center;padding:8px 11px;border-radius:8px;cursor:pointer;font-size:13.5px;color:var(--txt);text-decoration:none}
.menu a:hover{background:#f0f6fe}
.menu a.danger{color:var(--red2)}
.menu a svg{width:15px;height:15px;opacity:.7}
.menu hr{border:none;border-top:1px solid var(--line2);margin:5px 4px}
.overlay{position:fixed;inset:0;background:rgba(23,38,58,.45);z-index:150;display:flex;align-items:flex-start;justify-content:center;padding:5vh 14px;overflow-y:auto}
.modal{background:var(--card);border-radius:18px;max-width:640px;width:100%;padding:22px 24px;box-shadow:0 24px 60px rgba(23,38,58,.28)}
.modal.wide{max-width:820px}
.modal h2{margin:0 0 4px;font-size:17px}
.modal .x{float:right;border:none;background:none;font-size:20px;cursor:pointer;color:var(--mut);line-height:1}
.f2{display:grid;grid-template-columns:1fr 1fr;gap:0 14px}
pre.log{background:#101826;color:#cfe3d4;padding:14px;border-radius:12px;height:46vh;overflow:auto;font-size:12px;line-height:1.6;white-space:pre-wrap;word-break:break-all;margin:0}
.term{background:#0b1220;color:#c9e7c2;padding:14px;border-radius:12px;height:52vh;overflow:auto;font-family:ui-monospace,Menlo,monospace;font-size:12.5px;line-height:1.55;white-space:pre-wrap;word-break:break-all}
.keys{display:flex;gap:7px;flex-wrap:wrap;margin-top:10px}
.keys button{background:#fff;color:#41505f;border:1px solid #d7e1ee;border-radius:9px;padding:9px 14px;font-size:13.5px;cursor:pointer}
.tabs{display:flex;gap:6px;flex-wrap:wrap;margin-bottom:14px}
.tabs button{background:#fff;border:1px solid #d7e1ee;border-radius:20px;padding:7px 16px;cursor:pointer;font-size:13.5px;color:#41505f}
.tabs button.on{background:linear-gradient(135deg,#3d8bff,#1f6ae0);color:#fff;border-color:transparent}
.kv{display:grid;grid-template-columns:124px 1fr;gap:9px 14px;font-size:13.5px;margin:0}
.kv dt{color:var(--mut)}.kv dd{margin:0;word-break:break-all}
.expand-row>td{background:#f7fafd;padding:16px 18px 20px;height:auto;white-space:normal;overflow:visible}
.expand-row h1{font-size:17px;margin:0}
.expand-box{animation:drw .15s ease-out}
@keyframes drw{from{opacity:.3}to{opacity:1}}
.bottomnav{display:none}
.toast{position:fixed;left:50%;bottom:96px;transform:translateX(-50%);background:#22334a;color:#fff;padding:11px 20px;border-radius:12px;z-index:300;box-shadow:0 10px 30px rgba(23,38,58,.3);font-size:13.5px;max-width:92vw;text-align:center}
.nasoverlay{z-index:180}
.nascrumbs{display:flex;gap:4px;flex-wrap:wrap;align-items:center;margin:10px 0 8px;font-size:13px}
.nascrumbs a{cursor:pointer;color:var(--blue2);padding:3px 7px;border-radius:7px;text-decoration:none;word-break:break-all}
.nascrumbs a:hover{background:var(--bluebg)}
.nascrumbs .sep{color:#b9c6d4}
.nasroots{display:flex;gap:7px;flex-wrap:wrap;margin-bottom:10px}
.naslist{border:1px solid var(--line);border-radius:13px;overflow:hidden;max-height:46vh;overflow-y:auto}
.nasrow{display:flex;align-items:center;gap:10px;width:100%;text-align:left;background:#fff;border:none;border-bottom:1px solid var(--line2);padding:11px 13px;cursor:pointer;font-size:13.5px;color:var(--txt);font-family:inherit}
.nasrow:last-child{border-bottom:none}
.nasrow:hover{background:#f0f6fe}
.nasrow .ic{flex:none;width:20px;text-align:center}
.nasrow .nm{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:600}
.nasrow .meta{flex:none;color:var(--mut);font-size:12px}
@media (max-width:820px){.nasrow .mdate{display:none}}
.nasempty{padding:26px 16px;text-align:center;color:var(--mut);line-height:1.8}
.spin{display:inline-block;width:13px;height:13px;border:2px solid #cfdff5;border-top-color:var(--blue);border-radius:50%;animation:sp .7s linear infinite;vertical-align:-2px}
@keyframes sp{to{transform:rotate(360deg)}}

/* 窄窗口（飞牛窗口常只有 1280-1400）：端口保底不截断，低优先列先让位 */
@media (max-width:1560px){
 .main{padding:20px 20px 80px}
 table.cont-table col:nth-child(2){width:132px!important}
 table.cont-table col:nth-child(4){width:152px!important}
 table.cont-table col:nth-child(7){width:216px!important}
 table.cont-table col:nth-child(6){width:0!important}table.cont-table th:nth-child(6),table.cont-table td:nth-child(6){padding:0!important;font-size:0}
}
@media (max-width:1320px){
 .side{width:196px}
 table.cont-table col:nth-child(2){width:118px!important}
 table.cont-table col:nth-child(4){width:146px!important}
 table.cont-table col:nth-child(7){width:204px!important}
 table.cont-table col:nth-child(5){width:0!important}table.cont-table th:nth-child(5),table.cont-table td:nth-child(5){padding:0!important;font-size:0}
 tbody td{padding:8px 9px}
}
@media (max-width:820px){
 .side{display:none}
 .main{padding:16px 14px 96px}
 .phead{gap:8px}
 .phead h1{font-size:21px}
 .phead .sub{flex-basis:100%;order:3}
 .phead .sp{display:none}
 .phead .btn{padding:8px 12px;font-size:13px}
 .cb-full{display:none}.cb-plus{display:inline;font-size:19px;line-height:1}
 .createbtn{width:40px;height:40px;padding:0;border-radius:12px}
 .toolbar input{order:-1;flex-basis:100%;max-width:none!important}
 .updbanner{display:flex;align-items:center;flex-wrap:wrap;gap:10px;background:linear-gradient(135deg,#fff3e2,#ffe9cf);border:1px solid #ffd9ae;border-radius:15px;padding:13px 15px;margin-bottom:12px}
 .updbanner b{font-size:14.5px;display:block}
 .updbanner span{font-size:12px;color:#9a6a35}
 .updbanner .btn{margin-left:auto}
 .f2{grid-template-columns:1fr}
 .stats{grid-template-columns:repeat(2,1fr)}
 .stat{padding:12px 14px}
 .stat b{font-size:22px}
 .hero{padding:16px;gap:14px}
 .hero .ring{width:78px;height:78px}
 a.golink{display:inline-block;padding:2px 0}
 .tblwrap{background:transparent;border:none;box-shadow:none;overflow:visible}
 table,tbody,tr,td{display:block;width:100%}
 thead{display:none}
 tbody tr{background:var(--card);border:1px solid var(--line);border-radius:15px;padding:12px 14px;margin-bottom:10px;box-shadow:var(--shadow);position:relative}
 tbody tr.hasnotapp{box-shadow:inset 3px 0 0 var(--blue),var(--shadow)}
 tbody tr.hasupd{box-shadow:inset 3px 0 0 var(--orange),var(--shadow)}
 tbody td{border:none;padding:2px 0;height:auto;white-space:normal;overflow:visible}
 td.c-name{padding-right:100px}
 td .cellsub{display:block;white-space:normal;overflow:visible;text-overflow:clip;line-height:1.55;margin-top:3px;word-break:break-all}
 td.c-name .cellmain{display:flex;align-items:center;flex-wrap:wrap;gap:2px 6px}
 td.c-name .cname{flex:1 1 auto;min-width:0;white-space:normal;word-break:break-all;line-height:1.4}
 td.c-name .mstate{flex:none}
 .ibtn.mhide{display:none}
 td.c-acts{position:absolute;top:10px;right:8px;width:auto;padding:0}
 td.c-meta{font-size:12.5px;color:#64748a}
 td.c-hide{display:none}
 .mstate{display:inline-flex;margin-left:7px;vertical-align:1px}
 .mres{display:inline;float:right;color:var(--mut);font-size:12px}
 .acts{justify-content:flex-end}
 .bottomnav{display:flex;position:fixed;left:0;right:0;bottom:0;background:rgba(255,255,255,.96);border-top:1px solid var(--line);padding:6px 4px calc(6px + env(safe-area-inset-bottom));z-index:100}
 .bottomnav a{flex:1;text-align:center;color:#8a99ab;text-decoration:none;font-size:11px;padding:5px 2px;border-radius:10px;cursor:pointer;position:relative}
 .bottomnav a svg{width:20px;height:20px;display:block;margin:0 auto 2px}
 .bottomnav a.on{color:var(--blue2)}
 .bottomnav .bdg{position:absolute;top:0;right:calc(50% - 20px);background:var(--orange);color:#fff;font-size:10px;border-radius:20px;padding:0 6px;line-height:16px;font-weight:700}
 .kv{grid-template-columns:92px 1fr}
}
</style></head><body>
<div class="layout">
<aside class="side">
<div class="logo"><div class="seal">舱</div><div><b>墨舱</b><span>InkDock · Docker 管理</span></div></div>
<nav class="nav" id="sidenav"></nav>
<div class="foot">仅飞牛管理员可进入<br>删除需二次确认 · 写操作记审计</div>
</aside>
<main class="main"><div id="app">加载中…</div></main>
</div>
<nav class="bottomnav" id="bottomnav"></nav>
<div id="modalroot"></div><div id="menuroot"></div>
<script>
var BASE="__BASE__";
var ICONS={
overview:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="8" height="8" rx="2"/><rect x="13" y="3" width="8" height="5" rx="2"/><rect x="13" y="10" width="8" height="11" rx="2"/><rect x="3" y="13" width="8" height="8" rx="2"/></svg>',
containers:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 8l-9-5-9 5v8l9 5 9-5z"/><path d="M3 8l9 5 9-5M12 13v8"/></svg>',
images:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="9" cy="9" r="2"/><path d="M21 15l-5-5-9 9"/></svg>',
compose:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 3l9 5-9 5-9-5z"/><path d="M3 13l9 5 9-5"/></svg>',
volumes:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/></svg>',
networks:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="5" r="2.5"/><circle cx="5" cy="19" r="2.5"/><circle cx="19" cy="19" r="2.5"/><path d="M12 7.5V12m0 0l-5.5 4.5M12 12l5.5 4.5"/></svg>',
events:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 6h16M4 12h16M4 18h10"/></svg>',
settings:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3.2"/><path d="M19 12a7 7 0 00-.1-1.2l2-1.6-2-3.4-2.4 1a7 7 0 00-2-1.2L14 3h-4l-.5 2.6a7 7 0 00-2 1.2l-2.4-1-2 3.4 2 1.6A7 7 0 005 12c0 .4 0 .8.1 1.2l-2 1.6 2 3.4 2.4-1a7 7 0 002 1.2L10 21h4l.5-2.6a7 7 0 002-1.2l2.4 1 2-3.4-2-1.6c.1-.4.1-.8.1-1.2z"/></svg>',
play:'<svg viewBox="0 0 24 24" fill="currentColor"><path d="M7 4.5v15l13-7.5z"/></svg>',
stop:'<svg viewBox="0 0 24 24" fill="currentColor"><rect x="6" y="6" width="12" height="12" rx="2"/></svg>',
restart:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M20 12a8 8 0 11-2.3-5.6M20 3v4h-4"/></svg>',
pause:'<svg viewBox="0 0 24 24" fill="currentColor"><rect x="6" y="5" width="4" height="14" rx="1"/><rect x="14" y="5" width="4" height="14" rx="1"/></svg>',
logs:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 3h9l4 4v14H6z"/><path d="M9 12h7M9 16h7M9 8h3"/></svg>',
term:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M4 17l6-5-6-5M12 19h8"/></svg>',
info:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/></svg>',
edit:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M16.5 4.5l3 3L8 19l-4 1 1-4z"/></svg>',
trash:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 7h16M9 7V4h6v3m-8 0l1 13h8l1-13"/></svg>',
more:'<svg viewBox="0 0 24 24" fill="currentColor"><circle cx="12" cy="5" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="12" cy="19" r="1.8"/></svg>',
up:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M12 19V5m0 0l-6 6m6-6l6 6"/></svg>',
down:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M12 5v14m0 0l6-6m-6 6l-6-6"/></svg>',
tag:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 3h8l10 10-8 8L3 11z"/><circle cx="8" cy="8" r="1.6"/></svg>',
check:'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4"><path d="M4 12.5l5 5L20 6.5"/></svg>'};
var PAGES=[["overview","总览","概览"],["containers","容器","资源"],["images","镜像",""],["compose","Compose",""],["volumes","卷",""],["networks","网络",""],["events","事件 / 审计","系统"],["settings","设置",""]];
var cur="overview",detail=null,detailTab="info",logTimer=null,execSess=null,execOffset=0,execTimer=null;
var contCache=[];
var updateMap={},imgUpdateMap={},lastCheckAt="",cacheLoaded={},contFilter="all",contQuery="";
var imgCheckKnown=false,ovNotApp=null; /* 总览两数是否有数据：没数据才显示 -，查完为 0 就显示 0 */
function esc(s){return String(s==null?"":s).replace(/[&<>"']/g,function(c){return {"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]})}
function api(path,opts){return fetch(BASE+path,opts).then(function(r){
  if(!r.ok){return r.text().then(function(t){var m=t;try{m=JSON.parse(t).error||t}catch(e){}throw new Error(m||("HTTP "+r.status))})}
  return r.json()})}
function post(path,body){return api(path,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(body)})}
function size(n){if(n==null||n<0)return "-";var u=["B","KB","MB","GB","TB"],i=0;while(n>=1024&&i<4){n/=1024;i++}return n.toFixed(i?1:0)+" "+u[i]}
function dt(ts){if(!ts)return "-";return new Date(ts*1000).toLocaleString("zh-CN",{hour12:false})}
function dtShort(ts){if(!ts)return "-";var d=new Date(ts*1000),p=function(x){return (x<10?"0":"")+x};
  return p(d.getMonth()+1)+"-"+p(d.getDate())+" "+p(d.getHours())+":"+p(d.getMinutes())}
function stateInfo(s){return {running:["运行中","ok","run"],exited:["已停止","","stop"],paused:["已暂停","pause","pause"],created:["已创建","","stop"],restarting:["重启中","pause","pause"],dead:["异常","bad","bad"],removing:["删除中","bad","bad"]}[s]||[s,"","stop"]}
function stateTag(s){var i=stateInfo(s);return '<span class="tag '+i[1]+'"><span class="dot '+i[2]+'"></span>'+esc(i[0])+"</span>"}
/* 镜像更新与容器更新严格分开：
   imageUpdate=镜像有新版本，只在镜像页检查/拉取，容器页仅凭镜像检查缓存提示；
   notApplied=本地镜像已更新但容器未应用，只在容器页重建应用，容器列表接口直接给出。 */
function imgRefKey(ref){
  ref=String(ref||"").trim();
  if(!ref||ref.indexOf("sha256:")===0||ref.indexOf("<none>")===0)return "";
  ref=ref.replace(/^(docker\.io|index\.docker\.io|registry-1\.docker\.io)\//,"").replace(/^library\//,"");
  var at=ref.indexOf("@");if(at>=0)ref=ref.slice(0,at);
  if(ref.lastIndexOf(":")<=ref.lastIndexOf("/"))ref+=":latest";
  return ref;
}
function imgUpdFor(ref){var k=imgRefKey(ref);return k?imgUpdateMap[k]:undefined}
function setImgUpdates(list){
  imgUpdateMap={};
  if(list&&list.length)imgCheckKnown=true;
  (list||[]).forEach(function(u){
    [u.image,u.name].forEach(function(r){var k=imgRefKey(r);if(k)imgUpdateMap[k]=u});
  });
}
function contState(c){var u=updateMap[c.Id]||{};
  var iu=imgUpdFor(c.imageDisplay||c.Image)||{};
  return {imageUpdate:!!iu.imageUpdate,notApplied:!!(u.notApplied||c.notApplied),
    containerImageId:u.containerImageId||c.containerImageId||"",tagImageId:u.tagImageId||c.tagImageId||"",u:iu}}
/* 镜像有更新数（按镜像去重，来自镜像检查缓存） */
function imgUpdCount(){var seen={},n=0;
  Object.keys(imgUpdateMap).forEach(function(k){var u=imgUpdateMap[k];
    if(u.imageUpdate&&!seen[u.name||k]){seen[u.name||k]=1;n++}});
  return n}
/* 容器未应用数（本地 ID 对比；优先容器缓存，其次总览接口给的数，最后容器检查缓存） */
function notAppCount(){var n=0;
  if(contCache.length){contCache.forEach(function(c){if(contState(c).notApplied)n++});return n}
  if(ovNotApp!=null)return ovNotApp;
  return Object.keys(updateMap).filter(function(k){return updateMap[k].notApplied}).length}
function notAppKnown(){return contCache.length>0||ovNotApp!=null||Object.keys(updateMap).length>0}
function nav(){
  var h="",lastGrp=null;
  PAGES.forEach(function(p){
    if(p[2]&&p[2]!==lastGrp){h+='<div class="grp">'+p[2]+"</div>";lastGrp=p[2]}
    var bn=p[0]==="containers"?notAppCount():(p[0]==="images"?imgUpdCount():0);
    var bdg=bn?'<span class="bdg">'+bn+"</span>":"";
    h+='<a class="'+(cur===p[0]?"on":"")+'" onclick="go(\''+p[0]+'\')">'+ICONS[p[0]]+p[1]+bdg+"</a>";
  });
  document.getElementById("sidenav").innerHTML=h;
  var bn=[["overview","总览"],["containers","容器"],["images","镜像"],["compose","Compose"],["more","更多"]];
  document.getElementById("bottomnav").innerHTML=bn.map(function(p){
    var on=cur===p[0]||(p[0]==="more"&&["volumes","networks","events","settings"].indexOf(cur)>=0);
    var bn=p[0]==="containers"?notAppCount():(p[0]==="images"?imgUpdCount():0);
    var bdg=bn?'<span class="bdg">'+bn+"</span>":"";
    var ic=p[0]==="more"?ICONS.more:ICONS[p[0]];
    return '<a class="'+(on?"on":"")+'" onclick="'+(p[0]==="more"?"moreSheet(event)":"go('"+p[0]+"')")+'">'+ic+p[1]+bdg+"</a>";
  }).join("");
}
function moreSheet(ev){
  showMenu(ev,[["volumes","卷",ICONS.volumes],["networks","网络",ICONS.networks],["events","事件 / 审计",ICONS.events],["settings","设置",ICONS.settings]]
    .map(function(x){return {label:x[1],icon:x[2],fn:"go('"+x[0]+"')"}}));
}
function go(p){cur=p;detail=null;stopStreams();closeMenu();nav();render()}
function stopStreams(){if(logTimer){clearInterval(logTimer);logTimer=null}if(execTimer){clearTimeout(execTimer);execTimer=null}}
function toast(m){var t=document.createElement("div");t.className="toast";t.textContent=m;document.body.appendChild(t);setTimeout(function(){t.remove()},3200)}
function fail(e){document.getElementById("app").innerHTML='<div class="phead"><h1>总览</h1></div><div class="err"><b>连接 Docker 失败</b><p style="margin:8px 0">'+esc(e.message)+'</p><button class="btn" onclick="render()">重试</button></div>'}
function render(){
  document.getElementById("app").innerHTML='<div class="empty"><span class="spin"></span> 加载中…</div>';
  ({overview:pgOverview,containers:pgContainers,images:pgImages,compose:pgCompose,volumes:pgVolumes,networks:pgNetworks,events:pgEvents,settings:pgSettings}[cur]||pgOverview)();
}
function phead(title,sub,actions){
  return '<div class="phead"><h1>'+title+'</h1><span class="sub">'+sub+'</span><span class="sp"></span>'+(actions||"")+"</div>";
}
/* 菜单 */
function showMenu(ev,items){
  ev.stopPropagation();
  var root=document.getElementById("menuroot");
  root.innerHTML='<div class="menu" id="ctxmenu">'+items.map(function(it){
    if(it.sep)return "<hr>";
    return '<a class="'+(it.danger?"danger":"")+'" onclick="closeMenu();'+it.fn+'">'+(it.icon||"")+esc(it.label)+"</a>";
  }).join("")+"</div>";
  var m=document.getElementById("ctxmenu");
  var x=Math.min(ev.clientX,innerWidth-m.offsetWidth-10),y=ev.clientY+6;
  if(y+m.offsetHeight>innerHeight-10)y=Math.max(10,ev.clientY-m.offsetHeight-6);
  m.style.left=Math.max(8,x)+"px";m.style.top=y+"px";
}
function closeMenu(){document.getElementById("menuroot").innerHTML=""}
document.addEventListener("click",function(e){if(!e.target.closest(".menu"))closeMenu()});
/* 弹窗 */
function showModal(html,wide){
  document.getElementById("modalroot").innerHTML='<div class="overlay" onclick="if(event.target===this)closeModal()"><div class="modal'+(wide?" wide":"")+'"><button class="x" onclick="closeModal()">×</button>'+html+"</div></div>";
}
function closeModal(){document.getElementById("modalroot").innerHTML=""}
/* 页内确认弹窗（不用原生 confirm：样式统一，自动化/穿透环境也不会被自动取消） */
var confirmResolve=null;
function confirmDlg(title,body,okText){
  return new Promise(function(resolve){
    confirmResolve=resolve;
    showModal("<h2>"+esc(title)+"</h2><p class='mut' style='line-height:1.9;white-space:pre-line'>"+esc(body)+"</p>"+
    "<div class='row' style='justify-content:flex-end;margin-top:16px'>"+
    "<button class='btn ghost' onclick='confirmDone(false)'>取消</button>"+
    "<button class='btn' onclick='confirmDone(true)'>"+esc(okText||"确定")+"</button></div>");
  });
}
function confirmDone(ok){closeModal();if(confirmResolve){var r=confirmResolve;confirmResolve=null;r(ok)}}
/* 行内展开：详情插在当前行下方，页面不跳动 */
function expandUnder(key,html){
  var old=document.querySelector('tr.expand-row[data-key="'+key+'"]');
  document.querySelectorAll("tr.expand-row").forEach(function(r){if(r!==old)r.remove()});
  if(old){old.querySelector(".expand-box").innerHTML='<button class="ibtn" style="float:right" title="收起" onclick="closeExpand()">×</button>'+html;return old}
  var anchor=document.querySelector('tr[data-key="'+key+'"]');
  if(!anchor)return null;
  var tr=document.createElement("tr");
  tr.className="expand-row";tr.setAttribute("data-key",key);
  tr.innerHTML='<td colspan="'+anchor.cells.length+'"><div class="expand-box"><button class="ibtn" style="float:right" title="收起" onclick="closeExpand()">×</button>'+html+"</div></td>";
  anchor.parentNode.insertBefore(tr,anchor.nextSibling);
  return tr;
}
function closeExpand(){
  document.querySelectorAll("tr.expand-row").forEach(function(r){r.remove()});
  detail=null;stopStreams();
}
document.addEventListener("keydown",function(e){if(e.key==="Escape"){closeExpand();closeModal();closeMenu()}});
function lines(id){return document.getElementById(id).value.split("\n").map(function(s){return s.trim()}).filter(Boolean)}
function val(id){return document.getElementById(id).value.trim()}
/* ---- 总览 ---- */
function pgOverview(){
  loadCheckCache("images");loadCheckCache("containers");
  api("/api/overview").then(function(d){
    if(typeof d.notApplied==="number")ovNotApp=d.notApplied;
    var i=d.info||{},df=d.df||{};
    var imgSize=0,contSize=0,volSize=0,cacheSize=0;
    (df.Images||[]).forEach(function(x){imgSize+=x.Size||0});
    (df.Containers||[]).forEach(function(x){contSize+=x.SizeRw||0});
    (df.Volumes||[]).forEach(function(x){if(x.UsageData&&x.UsageData.Size>0)volSize+=x.UsageData.Size});
    (df.BuildCache||[]).forEach(function(x){cacheSize+=x.Size||0});
    var total=imgSize+contSize+volSize+cacheSize||1;
    var runPct=i.Containers?Math.round((i.ContainersRunning||0)/i.Containers*100):0;
    var diskRow=function(label,v,color){
      return '<div class="row" style="margin-bottom:10px"><span style="width:104px">'+label+'</span><div class="dbar" style="flex:1"><i style="width:'+Math.max(1.5,v/total*100)+'%;'+(color?"background:"+color:"")+'"></i></div><b style="width:92px;text-align:right">'+size(v)+"</b></div>";
    };
    document.getElementById("app").innerHTML=
    phead("总览","Docker "+esc(d.version.Version)+" · API "+esc(d.version.ApiVersion)+" · "+esc(d.version.Os)+"/"+esc(d.version.Arch),
      '<button class="btn ghost" onclick="render()">刷新</button>')+
    '<div class="hero"><div class="ring" style="background:conic-gradient(#22b45e '+runPct+'%,#e1e9f3 0)"><i><b>'+(i.ContainersRunning||0)+"/"+(i.Containers||0)+"</b><span>运行中容器</span></i></div>"+
    '<div style="flex:1;min-width:220px"><h2>Docker 引擎正常</h2><div class="mut">已暂停 '+(i.ContainersPaused||0)+" · 已停止 "+(i.ContainersStopped||0)+" · CPU "+(i.NCPU||"-")+" 核 · 内存 "+size(i.MemTotal)+"</div>"+
    '<div class="mut small" style="margin-top:4px">操作者 '+esc(d.actor)+" · Socket <span class=mono>"+esc(d.socket)+"</span></div></div>"+
    '<div class="row"><button class="btn amber" onclick="go(\'images\');setTimeout(checkImageUpdates,600)">检查镜像更新</button>'+
    '<button class="btn ghost" onclick="pruneAsk(\'system\')">系统清理</button></div></div>'+
    '<div class="stats">'+
    stat(i.Containers||0,"容器","containers","containers")+stat(i.Images||0,"镜像","images","images")+
    stat(d.volumes,"卷","volumes","volumes")+stat(d.networks,"网络","networks","networks")+
    statId("ov-imgupd",imgCheckKnown?imgUpdCount():"-","镜像有更新","images","up")+
    statId("ov-notapp",notAppKnown()?notAppCount():"-","容器未应用新镜像","containers","check")+"</div>"+
    '<div class="card"><h2>磁盘占用（合计 '+size(total)+'）</h2>'+
    diskRow("镜像",imgSize)+diskRow("容器可写层",contSize,"linear-gradient(90deg,#ffa03d,#f07d0a)")+
    diskRow("卷",volSize,"linear-gradient(90deg,#9a7ac0,#7a5aa0)")+diskRow("构建缓存",cacheSize,"linear-gradient(90deg,#a8b8c8,#8496ab)")+
    '<div class="row" style="margin-top:14px">'+
    '<button class="btn ghost" onclick="pruneAsk(\'containers\')">清理停止容器</button>'+
    '<button class="btn ghost" onclick="pruneAsk(\'images\')">清理未用镜像</button>'+
    '<button class="btn ghost" onclick="pruneAsk(\'networks\')">清理未用网络</button>'+
    '<button class="btn ghost" onclick="pruneAsk(\'build\')">清理构建缓存</button>'+
    '<button class="btn ghost" onclick="pruneAsk(\'volumes\')">清理未用卷</button></div></div>';
  }).catch(fail);
}
function stat(v,l,page,icon){
  return '<div class="stat" onclick="go(\''+page+'\')"><span class="ic">'+ICONS[icon]+'</span><b>'+esc(v)+"</b><span>"+esc(l)+"</span></div>";
}
function statId(id,v,l,page,icon){
  return '<div class="stat" onclick="go(\''+page+'\')"><span class="ic">'+ICONS[icon]+'</span><b id="'+id+'">'+esc(v)+"</b><span>"+esc(l)+"</span></div>";
}
/* 总览两个待处理数分开：镜像有更新（镜像检查缓存）/ 容器未应用（本地对比缓存） */
function updateOverviewCounts(){
  var a=document.getElementById("ov-imgupd"),b=document.getElementById("ov-notapp");
  if(a)a.textContent=imgCheckKnown?imgUpdCount():"-";
  if(b)b.textContent=notAppKnown()?notAppCount():"-";
}
function pruneAsk(kind){
  var names={containers:"所有已停止的容器",images:"所有未被容器使用的镜像",networks:"所有未用网络",build:"构建缓存",volumes:"所有未被容器使用的卷（卷内数据将丢失！）",system:"停止的容器 + 未用镜像 + 未用网络 + 构建缓存（不含卷）"};
  if(!confirm("确定清理"+names[kind]+"？"))return;
  post("/api/prune",{kind:kind}).then(function(d){
    var freed=0;
    var scan=function(o){if(!o||typeof o!=="object")return;if(o.SpaceReclaimed)freed+=o.SpaceReclaimed;Object.keys(o).forEach(function(k){scan(o[k])})};
    scan(d);
    toast("清理完成，回收 "+size(freed));render();
  }).catch(function(e){alert(e.message)});
}
/* ---- 容器 ---- */
function imgLabel(c){
  var img=c.imageDisplay||c.Image||"";
  if(img.indexOf("sha256:")===0)return "摘要 "+img.slice(0,19)+"…";
  return img;
}
function portList(c){
  var seen={},out=[];
  (c.Ports||[]).forEach(function(p){
    if(!p.PublicPort)return;
    var k=p.PublicPort+"→"+p.PrivatePort+(p.Type==="tcp"?"":"/"+p.Type);
    if(!seen[k]){seen[k]=1;out.push(k)}
  });
  return out;
}
function pgContainers(){
  api("/api/containers?stats=1").then(function(list){
    contCache=list;
    drawContainers();
  }).catch(fail);
}
function drawContainers(){
  loadCheckCache("images");
  var list=contCache;
  var counts={all:list.length,running:0,stopped:0,update:0,imgUpd:0,notApp:0};
  list.forEach(function(c){
    if(c.State==="running")counts.running++;else counts.stopped++;
    var st=contState(c);
    if(st.imageUpdate)counts.imgUpd++;
    if(st.notApplied)counts.notApp++;
    if(st.imageUpdate||st.notApplied)counts.update++;
  });
  var q=contQuery.toLowerCase();
  var shown=list.filter(function(c){
    if(contFilter==="running"&&c.State!=="running")return false;
    if(contFilter==="stopped"&&c.State==="running")return false;
    if(contFilter==="update"){var st=contState(c);if(!st.imageUpdate&&!st.notApplied)return false}
    if(q&&(c.name+" "+imgLabel(c)+" "+(c.project||"")).toLowerCase().indexOf(q)<0)return false;
    return true;
  });
  var chip=function(k,l){return '<button class="chip'+(contFilter===k?" on":"")+'" onclick="contFilter=\''+k+'\';drawContainers()">'+l+'<span class="n">'+counts[k]+"</span></button>"};
  var rows=shown.map(function(c){return contRow(c)}).join("");
  document.getElementById("app").innerHTML=
  phead("容器","共 "+list.length+" 个 · 运行中 "+counts.running+(counts.imgUpd?" · 镜像有新版 "+counts.imgUpd+"（去镜像页拉取）":"")+(counts.notApp?" · 未应用新镜像 "+counts.notApp:""),
    '<button class="btn ghost" onclick="render()">刷新</button><button class="btn teal createbtn" onclick="createContModal()"><span class="cb-full">+ 创建容器</span><span class="cb-plus">+</span></button>')+
  '<div class="toolbar'+(counts.update?" hasupd-t":"")+'"><div class="chips">'+chip("all","全部")+chip("running","运行中")+chip("stopped","已停止")+chip("update","待处理")+"</div>"+
  '<input placeholder="搜索名称 / 镜像 / 项目" value="'+esc(contQuery)+'" oninput="contQuery=this.value;drawContainers()" style="flex:1;min-width:150px;max-width:300px">'+
  '<span class="sp"></span>'+
  (counts.imgUpd?'<button class="btn amberlight" onclick="go(\'images\')">镜像有新版，去镜像页拉取</button>':"")+
  (counts.notApp?'<button class="btn upall" onclick="applyAll()">全部应用（'+counts.notApp+"）</button>":"")+"</div>"+
  (counts.update?'<div class="updbanner"><div><b>'+(counts.imgUpd?counts.imgUpd+" 个镜像有新版本":"")+(counts.imgUpd&&counts.notApp?" · ":"")+(counts.notApp?counts.notApp+" 个容器未应用新镜像":"")+'</b><span>更新分两步、两页分开做：第 1 步在镜像页检查并拉取新镜像；第 2 步回容器页应用新镜像（重建容器，保留原配置，失败后尝试回滚）</span></div>'+
    (counts.imgUpd?'<button class="btn amber" onclick="go(\'images\')">去镜像页拉取</button>':"")+
    (counts.notApp?'<button class="btn" onclick="applyAll()">全部应用</button>':"")+"</div>":"")+
  (shown.length?
    '<div class="tblwrap"><table class="cont-table"><colgroup><col><col style="width:152px"><col><col style="width:168px"><col style="width:140px"><col style="width:114px"><col style="width:224px"></colgroup>'+
    "<thead><tr><th>名称</th><th>状态</th><th>镜像</th><th>端口</th><th>资源</th><th>创建</th><th style='text-align:right'>操作</th></tr></thead><tbody>"+rows+"</tbody></table></div>"
    :'<div class="card empty">没有符合条件的容器。</div>');
  var inp=document.querySelector(".toolbar input");
  if(inp&&contQuery){inp.focus();inp.setSelectionRange(inp.value.length,inp.value.length)}
}
function contRow(c){
  var st=contState(c),upd=st.u;
  var hasUpd=st.imageUpdate,notApp=st.notApplied;
  var ref=imgLabel(c);
  var ports=portList(c);
  var portsHtml=ports.length?'<span class="ports">'+ports.map(function(p){return '<span class="pt">'+esc(p)+"</span>"}).join("")+"</span>":'<span class="mut">-</span>';
  var res='<span class="mut">-</span>';
  if(c.stats){
    var cpu=c.stats.cpuPercent,mem=c.stats.memPercent;
    var cls=function(v){return v>85?"hot":(v>60?"warm":"")};
    res='<div class="resline"><span style="width:52px">CPU '+cpu.toFixed(0)+'%</span><span class="bar"><i class="'+cls(cpu)+'" style="width:'+Math.min(100,cpu)+'%"></i></span></div>'+
        '<div class="resline"><span style="width:52px" title="'+size(c.stats.memUsage)+" / "+size(c.stats.memLimit)+'">内存 '+mem.toFixed(0)+'%</span><span class="bar"><i class="'+cls(mem)+'" style="width:'+Math.min(100,mem)+'%"></i></span></div>';
  }
  var sub=c.project?esc(c.project)+(c.service?" / "+esc(c.service):""):"";
  var acts='<div class="acts">';var dis=upgState[c.Id]?' disabled':'';
  if(notApp)acts+='<button class="ibtn apply" title="应用新镜像：按原配置重建容器（只重建，不拉取）\"'+dis+' onclick="applyOne(\''+c.Id+"','"+esc(c.name)+"')\">"+ICONS.check+"</button>";
  if(c.State==="running"){
    acts+='<button class="ibtn" title="重启\"'+dis+' onclick="contAct(\''+c.Id+"','restart','"+esc(c.name)+"')\">"+ICONS.restart+"</button>";
    acts+='<button class="ibtn mhide" title="停止\"'+dis+' onclick="contAct(\''+c.Id+"','stop','"+esc(c.name)+"')\">"+ICONS.stop+"</button>";
  }else if(c.State==="paused"){
    acts+='<button class="ibtn" title="恢复\"'+dis+' onclick="contAct(\''+c.Id+"','unpause','"+esc(c.name)+"')\">"+ICONS.play+"</button>";
  }else{
    acts+='<button class="ibtn" title="启动\"'+dis+' onclick="contAct(\''+c.Id+"','start','"+esc(c.name)+"')\">"+ICONS.play+"</button>";
  }
  acts+='<button class="ibtn mhide" title="日志\"'+dis+' onclick="openDetail(\''+c.Id+'\',\'logs\')">'+ICONS.logs+"</button>";
  acts+='<button class="ibtn mhide" title="终端\"'+dis+' onclick="openDetail(\''+c.Id+'\',\'term\')">'+ICONS.term+"</button>";
  acts+='<button class="ibtn" title="更多\"'+dis+' onclick="contMenu(event,\''+c.Id+"','"+esc(c.name)+"','"+c.State+"','"+esc(ref)+"')\">"+ICONS.more+"</button></div>";
  var idCmp=(st.containerImageId&&st.tagImageId)?"容器用 "+st.containerImageId+" → 最新 "+st.tagImageId:"";
  var updTag=(hasUpd?' <span class="tag upd" style="cursor:pointer" onclick="go(\'images\')" title="'+esc("镜像有新版本（本地 "+(upd.localDigest||"")+" → 仓库 "+(upd.remoteDigest||"")+"），去镜像页拉取，拉完回容器页应用")+'">镜像有新版</span>':"")+
    (notApp?' <span class="tag notapp" title="'+esc("镜像已更新，容器未应用。"+idCmp)+'">未应用新镜像</span>':"");
  var upg=upgState[c.Id];
  var mTags=upg?'<span class="tag '+(upg.phase==="apply"?"applying":"upgrading")+'">'+esc(upgLabel(upg))+'</span>':((hasUpd?' <span class="tag upd" style="cursor:pointer" onclick="go(\'images\')" title="去镜像页拉取">镜像有新版</span>':"")+(notApp?' <span class="tag notapp">未应用</span>':""));
  return '<tr data-key="cont-'+c.Id+'" class="'+(upg?"upgrading":(hasUpd?"hasupd":(notApp?"hasnotapp":"")))+'"'+(upg?' style="'+upgBg(upg)+'"':"")+'>'+
  '<td class="c-name"><div class="cellmain" title="'+esc(c.name)+'"><span class="dot '+stateInfo(c.State)[2]+'" style="margin-right:7px"></span><span class="cname">'+esc(c.name)+'</span><span class="mstate">'+stateTag(c.State)+mTags+"</span></div>"+
  (sub?'<div class="cellsub" title="'+esc(sub)+'">'+sub+"</div>":"")+"</td>"+
  '<td class="c-hide c-state">'+stateTag(c.State)+updTag+'<div class="cellsub" title="'+esc(c.Status)+'">'+esc(c.Status)+"</div></td>"+
  '<td class="c-meta"><div class="cellmain" style="font-weight:500" title="'+esc(c.Image)+'">'+esc(imgLabel(c))+"</div>"+
  (hasUpd?'<div class="cellsub"><a class="golink" onclick="go(\'images\')" title="去镜像页检查并拉取新镜像">镜像有新版，去镜像页拉取</a></div>':"")+
  (notApp?'<div class="cellsub" style="color:var(--blue2);font-weight:600" title="'+esc(idCmp)+'">镜像已更新，未应用'+(st.containerImageId?" · "+esc(st.containerImageId.slice(0,8))+"→"+esc(st.tagImageId.slice(0,8)):"")+"</div>":"")+"</td>"+
  '<td class="c-meta c-ports">'+portsHtml+(c.stats?'<span class="mres">CPU '+c.stats.cpuPercent.toFixed(0)+'%　内存 '+c.stats.memPercent.toFixed(0)+"%</span>":'<span class="mres">CPU —　内存 —</span>')+"</td>"+
  '<td class="c-hide">'+res+"</td>"+
  '<td class="c-hide mut" title="'+dt(c.Created)+'">'+dtShort(c.Created)+"</td>"+
  '<td class="c-acts">'+acts+"</td></tr>";
}
function contMenu(ev,id,name,state,ref){
  var items=[
    {label:"详情",icon:ICONS.info,fn:"openDetail('"+id+"','info')"},
    {label:"日志",icon:ICONS.logs,fn:"openDetail('"+id+"','logs')"},
    {label:"终端",icon:ICONS.term,fn:"openDetail('"+id+"','term')"},
    {label:"编辑重建",icon:ICONS.edit,fn:"openDetail('"+id+"','edit')"},
    {sep:true},
    {label:"应用新镜像（重建容器）",icon:ICONS.check,fn:"applyOne('"+id+"','"+name+"')"},
    {label:"镜像更新（去镜像页检查/拉取）",icon:ICONS.down,fn:"go('images')"},
  ];
  if(state==="running")items.push({label:"暂停",icon:ICONS.pause,fn:"contAct('"+id+"','pause','"+name+"')"});
  items.push({label:"改名",icon:ICONS.edit,fn:"contRename('"+id+"','"+name+"')"});
  items.push({label:"提交为镜像",icon:ICONS.tag,fn:"contCommit('"+id+"','"+name+"')"});
  items.push({label:"导出文件系统",icon:ICONS.down,fn:"location.href=BASE+'/api/containers/export?id="+id+"'"});
  items.push({sep:true});
  items.push({label:"删除容器",icon:ICONS.trash,danger:true,fn:"contRemove('"+id+"','"+name+"')"});
  showMenu(ev,items);
}
function contAct(id,a,name){
  post("/api/containers/action",{ID:id,Action:a,Name:name}).then(function(){toast(name+"："+a+" 完成");render()}).catch(function(e){alert(e.message)});
}
function contRemove(id,name){
  if(!confirm("确定删除容器「"+name+"」？此操作不可恢复（卷数据保留）。"))return;
  contAct(id,"remove",name);
}
function contRename(id,name){
  var n=prompt("新名称",name);if(!n||n===name)return;
  post("/api/containers/rename",{ID:id,Name:name,NewName:n}).then(render).catch(function(e){alert(e.message)});
}
function contCommit(id,name){
  var repo=prompt("提交为镜像（仓库名:标签）",name+"-backup:latest");if(!repo)return;
  var i=repo.lastIndexOf(":");
  post("/api/containers/commit",{ID:id,Name:name,Repo:i>0?repo.slice(0,i):repo,Tag:i>0?repo.slice(i+1):"latest"})
  .then(function(){toast("已提交为镜像 "+repo)}).catch(function(e){alert(e.message)});
}
function pollCheck(kind,onDone,onProg){
  api("/api/check-updates/status?kind="+kind).then(function(job){
    if(onProg)onProg(job);
    if(job.running){setTimeout(function(){pollCheck(kind,onDone,onProg)},1000)}
    else onDone(job);
  }).catch(function(){setTimeout(function(){pollCheck(kind,onDone,onProg)},2000)});
}
/* 打开页面先取上次检查缓存（有则直接显示标记和上次时间） */
function loadCheckCache(kind){
  if(cacheLoaded[kind])return;cacheLoaded[kind]=true;
  api("/api/check-updates/status?kind="+kind).then(function(job){
    if(!job||!job.results||!job.results.length)return;
    if(kind==="containers"){
      job.results.forEach(function(u){updateMap[u.id]=u});
    }else{
      setImgUpdates(job.results);
      if(job.finishedAt)imgCheckKnown=true;
      lastCheckAt=job.finishedAt||lastCheckAt;
    }
    nav();updateOverviewCounts();
    if(cur==="containers"&&!detail)drawContainers();
    if(cur==="images")drawImages();
  }).catch(function(){});
}
/* 拉取镜像（流式），成功 resolve；流内 error 视为失败 */
var upgState={};
function upgLabel(u){return "应用新镜像中…"}
function upgBg(u){var pct=u.phase==="apply"?100:(u.pct||0);var col=u.phase==="apply"?"rgba(59,130,246,.16)":"rgba(245,158,11,.22)";return "background:linear-gradient(90deg,"+col+" "+pct+"%,transparent "+pct+"%)"}
function setUpg(id,u){
  if(u)upgState[id]=u;else delete upgState[id];
  var row=document.querySelector('tr[data-key="cont-'+id+'"]');
  if(row&&u){row.classList.add("upgrading");row.setAttribute("style",upgBg(u));
    row.querySelectorAll(".acts .ibtn").forEach(function(b){b.disabled=true});
    var tag=row.querySelector(".mstate .tag");if(tag){tag.className="tag "+(u.phase==="apply"?"applying":"upgrading");tag.textContent=upgLabel(u)}}
  else if(row){row.classList.remove("upgrading");row.removeAttribute("style");
    row.querySelectorAll(".acts .ibtn").forEach(function(b){b.disabled=false})}
}
function pullRef(ref,onProg){
  var layers={};
  return fetch(BASE+"/api/images/pull",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({ref:ref})})
  .then(function(r){var reader=r.body.getReader(),dec=new TextDecoder(),buf="",errMsg="";
    return (function pump(){return reader.read().then(function(res){
      if(res.done){if(errMsg)throw new Error(errMsg);if(onProg)onProg(100);return}
      buf+=dec.decode(res.value,{stream:true});
      var parts=buf.split("\n");buf=parts.pop();
      parts.forEach(function(line){if(!line.trim())return;
        try{var j=JSON.parse(line);if(j.error)errMsg=j.error;
          if(onProg&&j.id&&j.progressDetail&&j.progressDetail.total){layers[j.id]={cur:j.progressDetail.current||0,total:j.progressDetail.total};
            var cur=0,tot=0;Object.keys(layers).forEach(function(k){cur+=layers[k].cur;tot+=layers[k].total});
            if(tot>0)onProg(Math.min(99,cur*100/tot))}}catch(e){}});
      return pump();
    })})()});
}
/* 只应用本地最新镜像：按原配置重建容器 */
function applyOne(id,name,noConfirm){
  if(!noConfirm)return confirmDlg("应用新镜像到容器「"+name+"」？","镜像已是本地最新，将按原配置重建容器（端口/挂载/环境变量/网络/重启策略保留）。\n重建期间容器会短暂停止；失败后尝试恢复原容器。","应用新镜像").then(function(ok){return ok?applyOne(id,name,true):false});
  toast("正在应用新镜像：重建容器「"+name+"」…");
  setUpg(id,{phase:"apply",pct:100});
  return post("/api/containers/apply-image",{id:id,name:name}).then(function(){
    setUpg(id,null);delete updateMap[id];nav();toast(name+" 已应用新镜像");closeExpand();render();return true;
  }).catch(function(e){setUpg(id,null);render();alert("应用新镜像失败："+e.message);return false});
}
function batchAction(ids,fn,label){
  var done=0,failed=[];
  (function next(){
    if(done>=ids.length){
      toast(label+"完成：成功 "+(ids.length-failed.length)+"，失败 "+failed.length);
      if(failed.length)alert("以下操作失败，请查看各容器的错误和恢复状态：\n"+failed.join("\n"));
      nav();render();return;
    }
    var id=ids[done],c=contCache.filter(function(x){return x.Id===id})[0];
    toast(label+"中（"+(done+1)+"/"+ids.length+"）"+(c?c.name:""));
    fn(id,c).then(function(ok){if(!ok)failed.push(c?c.name:id);done++;next()});
  })();
}
function applyAll(){
  var ids=contCache.filter(function(c){return contState(c).notApplied}).map(function(c){return c.Id});
  if(!ids.length)return;
  confirmDlg("全部应用新镜像到 "+ids.length+" 个容器？","镜像已是本地最新，逐个按原配置重建；每个容器重建时短暂停止；单个失败后尝试回滚并继续下一个。","全部应用").then(function(ok){
    if(ok)batchAction(ids,function(id,c){return applyOne(id,c?c.name:"",true)},"全部应用");
  });
}
function createContModal(prefillImage){
  showModal("<h2>创建容器</h2><div class='sub mut'>镜像不存在时自动拉取。端口/挂载/环境变量每行一条。</div>"+
  '<div class="f2"><div><label>容器名称</label><input id="ccname" style="width:100%" placeholder="如 my-nginx"></div>'+
  '<div><label>镜像 *</label><input id="ccimage" style="width:100%" placeholder="如 nginx:latest" value="'+esc(prefillImage||"")+'"></div></div>'+
  "<label>端口映射（宿主:容器）</label><textarea id='ccports' rows='2' placeholder='8080:80'></textarea>"+
  "<label>挂载（宿主路径:容器路径[:ro] 或 卷名:容器路径）</label><textarea id='ccvols' rows='2' placeholder='/vol1/data:/data'></textarea>"+
  "<label>环境变量（KEY=value）</label><textarea id='ccenv' rows='3'></textarea>"+
  '<div class="f2"><div><label>重启策略</label><select id="ccrestart" style="width:100%"><option>unless-stopped</option><option>always</option><option>on-failure</option><option>no</option></select></div>'+
  '<div><label>网络</label><input id="ccnet" style="width:100%" placeholder="留空默认 bridge，可填 host / 网络名"></div></div>'+
  "<label>启动命令（可选，覆盖镜像默认）</label><input id='cccmd' style='width:100%'>"+
  '<div class="row" style="margin-top:18px"><button class="btn teal" onclick="doCreateCont()">创建并启动</button><button class="btn ghost" onclick="closeModal()">取消</button></div>');
}
function doCreateCont(){
  var image=val("ccimage");if(!image){alert("镜像必填");return}
  toast("创建中（拉取镜像可能需要一会）…");
  post("/api/containers/create",{name:val("ccname"),image:image,ports:lines("ccports"),volumes:lines("ccvols"),
    env:lines("ccenv"),restart:document.getElementById("ccrestart").value,network:val("ccnet"),
    command:val("cccmd"),pull:true,start:true})
  .then(function(){closeModal();toast("容器已创建并启动");go("containers")})
  .catch(function(e){alert("创建失败："+e.message)});
}
/* ---- 容器详情 ---- */
function openDetail(id,tab){detail=id;detailTab=tab||"info";stopStreams();pgContainerDetail()}
function pgContainerDetail(){
  var c=contCache.filter(function(x){return x.Id===detail})[0]||{name:detail.slice(0,12),Id:detail};
  var tabs=[["info","详情"],["logs","日志"],["term","终端"],["edit","编辑重建"]];
  expandUnder("cont-"+detail,
  '<div class="phead"><h1>'+esc(c.name)+"</h1>"+(c.State?stateTag(c.State):"")+
  '<span class="sub">'+esc(imgLabel(c))+" · "+esc(c.Status||"")+'</span><span class="sp"></span>'+
  (contState(c).notApplied
    ?'<button class="btn" onclick="applyOne(\''+c.Id+"','"+esc(c.name)+"')\">应用新镜像</button>"
    :(contState(c).imageUpdate?'<button class="btn amber" onclick="go(\'images\')">镜像有新版，去镜像页拉取</button>':""))+"</div>"+
  '<div class="tabs">'+tabs.map(function(t){return '<button class="'+(detailTab===t[0]?"on":"")+'" onclick="detailTab=\''+t[0]+'\';stopStreams();pgContainerDetail()">'+t[1]+"</button>"}).join("")+'</div><div id="detailbody">加载中…</div>');
  ({info:detailInfo,logs:detailLogs,term:detailTerm,edit:detailEdit}[detailTab])();
}
function detailInfo(){
  api("/api/containers/inspect?id="+detail).then(function(d){
    var cfg=d.Config||{},host=d.HostConfig||{},ns=d.NetworkSettings||{};
    var env=(cfg.Env||[]).map(esc).join("<br>")||"-";
    var mounts=(d.Mounts||[]).map(function(m){return esc(m.Source)+" → "+esc(m.Destination)+(m.RW?"":" (只读)")}).join("<br>")||"-";
    var ports=Object.keys(ns.Ports||{}).map(function(k){var v=ns.Ports[k];return k+(v?" ← "+v.map(function(x){return x.HostPort}).join(","):"")}).join("<br>")||"-";
    var nets=Object.keys(ns.Networks||{}).map(function(k){return k+" ("+esc(ns.Networks[k].IPAddress||"")+")"}).join("<br>")||"-";
    document.getElementById("detailbody").innerHTML='<div class="card"><dl class="kv">'+
    "<dt>镜像</dt><dd>"+esc(cfg.Image)+"</dd><dt>命令</dt><dd class=mono>"+esc((cfg.Cmd||[]).join(" ")||((cfg.Entrypoint||[]).join(" "))||"-")+"</dd>"+
    "<dt>状态</dt><dd>"+esc(d.State.Status)+" · 重启策略 "+esc((host.RestartPolicy||{}).Name||"no")+" · 创建 "+esc(d.Created||"")+"</dd>"+
    "<dt>端口</dt><dd>"+ports+"</dd><dt>挂载</dt><dd>"+mounts+"</dd><dt>网络</dt><dd>"+nets+"</dd>"+
    "<dt>环境变量</dt><dd class=mono>"+env+"</dd></dl></div>"+
    '<div class="card"><h2>完整 Inspect JSON</h2><pre class="log" style="height:38vh">'+esc(JSON.stringify(d,null,2))+"</pre></div>";
  }).catch(function(e){document.getElementById("detailbody").innerHTML='<div class="err">'+esc(e.message)+"</div>"});
}
function detailLogs(){
  document.getElementById("detailbody").innerHTML=
  '<div class="toolbar"><input id="logq" placeholder="搜索日志" oninput="filterLog()" style="flex:1;min-width:160px;max-width:320px">'+
  '<label style="margin:0;font-weight:400"><input type="checkbox" id="follow" checked> 实时跟随</label>'+
  '<a class="btn ghost" href="'+BASE+"/api/containers/logs?id="+detail+'&tail=all&download=1">下载日志</a></div>'+
  '<pre class="log" id="logbox">加载中…</pre>';
  var ctrl=null;
  function load(){
    if(ctrl)ctrl.abort();
    ctrl=new AbortController();
    var follow=document.getElementById("follow").checked;
    fetch(BASE+"/api/containers/logs?id="+detail+"&tail=500"+(follow?"&follow=1":""),{signal:ctrl.signal}).then(function(r){
      var reader=r.body.getReader(),dec=new TextDecoder(),box=document.getElementById("logbox");box.textContent="";box.dataset.raw="";
      (function pump(){reader.read().then(function(res){
        if(res.done)return;
        box.dataset.raw+=dec.decode(res.value,{stream:true});
        filterLog();box.scrollTop=box.scrollHeight;pump();
      }).catch(function(){})})();
    }).catch(function(){});
  }
  window.filterLog=function(){
    var q=document.getElementById("logq").value,box=document.getElementById("logbox");
    var raw=box.dataset.raw||"";
    box.textContent=q?raw.split("\n").filter(function(l){return l.indexOf(q)>=0}).join("\n"):raw;
  };
  load();
  document.getElementById("follow").onchange=load;
}
function detailTerm(){
  document.getElementById("detailbody").innerHTML=
  '<div class="toolbar"><button class="btn teal" onclick="termStart()">连接终端 (/bin/sh)</button>'+
  '<span class="mut">容器需运行中；手机用下方快捷键。</span></div>'+
  '<div class="term" id="termbox">未连接</div>'+
  '<div class="row" style="margin-top:12px"><input id="terminput" placeholder="输入命令后回车" style="flex:1;min-width:180px" onkeydown="if(event.key===\'Enter\')termSend()">'+
  '<button class="btn" onclick="termSend()">发送</button></div>'+
  '<div class="keys">'+
  '<button onclick="termKey(\'\\x03\')">Ctrl+C</button><button onclick="termKey(\'\\x04\')">Ctrl+D</button>'+
  '<button onclick="termKey(\'\\t\')">Tab</button><button onclick="termKey(\'\\x1b[A\')">↑</button>'+
  '<button onclick="termKey(\'\\x1b[B\')">↓</button><button onclick="termKey(\'\\x1b[D\')">←</button>'+
  '<button onclick="termKey(\'\\x1b[C\')">→</button><button onclick="termKey(\'clear\\n\')">清屏</button></div>';
}
function termStart(){
  post("/api/exec/start",{id:detail,cmd:"/bin/sh"}).then(function(d){
    execSess=d.session;execOffset=0;
    document.getElementById("termbox").textContent="";
    termPoll();
  }).catch(function(e){alert(e.message)});
}
function termPoll(){
  if(!execSess)return;
  api("/api/exec/output?session="+execSess+"&offset="+execOffset).then(function(d){
    var box=document.getElementById("termbox");
    if(box&&d.data){box.textContent+=d.data.replace(/\x1b\[[0-9;?]*[a-zA-Z]/g,"");box.scrollTop=box.scrollHeight}
    execOffset=d.offset;
    if(d.closed){if(box)box.textContent+="\n[终端已退出]";execSess=null;return}
    execTimer=setTimeout(termPoll,300);
  }).catch(function(){execTimer=setTimeout(termPoll,1500)});
}
function termSend(){var i=document.getElementById("terminput");termKey(i.value+"\n");i.value=""}
function termKey(s){
  if(!execSess){alert("先连接终端");return}
  post("/api/exec/input",{session:execSess,data:s}).catch(function(e){alert(e.message)});
}
function detailEdit(){
  api("/api/containers/inspect?id="+detail).then(function(d){
    var cfg=d.Config||{},host=d.HostConfig||{};
    var ports=Object.keys(host.PortBindings||{}).map(function(k){
      var v=host.PortBindings[k][0];return (v.HostPort?v.HostPort+":":"")+k.replace("/tcp","")+(k.indexOf("/udp")>0?"/udp":"")}).join("\n");
    document.getElementById("detailbody").innerHTML='<div class="card">'+
    '<p class="mut" style="margin-top:0">修改后保留其余原配置重建（先改名备份，失败后尝试回滚）。每行一条。</p>'+
    "<label>端口映射（宿主:容器，如 8080:80）</label><textarea id='edports' rows='3'>"+esc(ports)+"</textarea>"+
    "<label>挂载（宿主路径:容器路径[:ro]）</label><textarea id='edvols' rows='3'>"+esc((host.Binds||[]).join("\n"))+"</textarea>"+
    "<label>环境变量（KEY=value）</label><textarea id='edenv' rows='5'>"+esc((cfg.Env||[]).join("\n"))+"</textarea>"+
    "<label>重启策略</label><select id='edrestart'>"+["no","always","unless-stopped","on-failure"].map(function(x){
      return "<option "+(((host.RestartPolicy||{}).Name||"no")===x?"selected":"")+">"+x+"</option>"}).join("")+"</select>"+
    '<div class="row" style="margin-top:16px"><button class="btn red" onclick="doRecreate()">重建容器</button></div></div>';
  }).catch(function(e){document.getElementById("detailbody").innerHTML='<div class="err">'+esc(e.message)+"</div>"});
}
function doRecreate(){
  if(!confirm("确定按新配置重建容器？原容器先改名备份，成功后删除，失败后尝试回滚。"))return;
  post("/api/containers/recreate",{id:detail,ports:lines("edports"),volumes:lines("edvols"),env:lines("edenv"),restart:document.getElementById("edrestart").value})
  .then(function(){toast("重建完成");closeExpand();render()}).catch(function(e){alert(e.message)});
}
/* ---- 镜像 ---- */
var imgCache=[];
function pgImages(){
  api("/api/images").then(function(list){
    imgCache=list;
    drawImages();
  }).catch(fail);
}
function drawImages(){
    loadCheckCache("images");
    var list=imgCache;
    var updN=0,errN=0;
    list.forEach(function(im){var t=(im.RepoTags||[])[0];var u=t?imgUpdFor(t):null;
      if(u&&u.imageUpdate)updN++;
      if(u&&(u.status==="error"||u.status==="unknown"))errN++});
    var rows=list.map(function(im){
      var tag=(im.RepoTags&&im.RepoTags[0])||"<none>:<none>";
      var dangling=tag.indexOf("<none>")===0;
      var origin=dangling&&im.RepoDigests&&im.RepoDigests[0]?im.RepoDigests[0].split("@")[0]:"";
      var dispName=dangling?("（悬空镜像"+(origin?"，原 "+origin:"")+"）"):tag;
      var u=dangling?null:imgUpdFor(tag);
      var iu=!!(u&&u.imageUpdate);
      var na=im.containersNotApplied||0;
      var used=im.usedByCount||0;
      var usedHtml=used
        ?'<span class="usedline" style="cursor:pointer" onclick="alert(this.title)" title="使用中：'+esc((im.usedByNames||[]).join("、"))+'"><span class="dot inuse"></span>'+used+' 个容器使用中</span>'
        :'<span class="usedline" title="没有容器在使用这个镜像"><span class="dot unused"></span>未被使用</span>';
      var chkHtml="";
      if(u&&u.status==="error")chkHtml=' <span style="color:var(--red2);font-weight:600;cursor:pointer" onclick="alert(this.title)" title="'+esc(u.message||"")+'">检查失败（点看原因）</span>';
      else if(u&&u.status==="unknown")chkHtml=' <span style="cursor:pointer" onclick="alert(this.title)" title="'+esc(u.message||"")+'">无法检查更新</span>';
      else if(u&&u.status==="pinned")chkHtml=' <span title="'+esc(u.message||"")+'">固定版本</span>';
      return "<tr data-key='img-"+im.Id+"' class='"+(iu?"hasupd":(na?"hasnotapp":""))+"'><td class='c-name'><div class='cellmain' title='"+esc(dangling?(origin?origin+"（标签已被新版镜像取代）":"无标签镜像"):tag)+"'><span class='cname'>"+esc(dispName)+"</span>"+
      (iu?' <span class="tag upd">镜像有更新</span>':"")+
      (na?' <span class="tag notapp" title="镜像已更新，这些容器还在用旧镜像，去容器页点「应用新镜像」">'+na+' 个容器未应用</span>':"")+"</div>"+
      "<div class='cellsub'><span class='mono'>"+esc(im.Id.replace("sha256:","").slice(0,12))+"</span> · "+usedHtml+
      (iu?' <span style="color:var(--amber);font-weight:600">仓库有新版本，拉取后到容器页应用</span>':"")+chkHtml+"</div></td>"+
      "<td class='c-meta'>"+size(im.Size)+"</td>"+
      "<td class='c-hide mut' title='"+dt(im.Created)+"'>"+dtShort(im.Created)+"</td>"+
      "<td class='c-acts'><div class='acts'>"+
      (iu?'<button class="ibtn upd" title="拉取更新（拉完去容器页应用新镜像）" onclick="imgPullUpdate(\''+esc(tag)+"')\">"+ICONS.down+"</button>":"")+
      (dangling?"":'<button class="ibtn" title="用此镜像创建容器" onclick="createContModal(\''+esc(tag)+"')\">"+ICONS.play+"</button>")+
      '<button class="ibtn" title="详情" onclick="imgInspect(\''+im.Id+"')\">"+ICONS.info+"</button>"+
      '<button class="ibtn" title="更多" onclick="imgMenu(event,\''+im.Id+"','"+esc(tag)+"')\">"+ICONS.more+"</button></div></td></tr>";
    }).join("");
    document.getElementById("app").innerHTML=
    phead("镜像","共 "+list.length+" 个"+(updN?" · "+updN+" 个镜像有更新":"")+(errN?" · "+errN+" 个检查失败":"")+(lastCheckAt?" · 上次检查 "+lastCheckAt.slice(11,16):""),
      '<button class="btn amberlight" id="imgcheckbtn" onclick="checkImageUpdates()">检查镜像更新</button>'+
      (updN?'<button class="btn amber" onclick="pullAllImageUpdates()">全部拉取更新（'+updN+'）</button>':"")+
      '<button class="btn ghost" onclick="pruneAsk(\'images\')">清理未用</button><button class="btn ghost" onclick="imgBuildModal()">构建镜像</button>'+
      '<label class="btn ghost" style="margin:0">导入 tar<input type="file" accept=".tar" style="display:none" onchange="imgImport(this)"></label>')+
    '<div class="card"><h2>拉取 / 搜索镜像</h2><div class="row"><input id="pullref" placeholder="如 nginx:latest 或 ghcr.io/owner/app:1.0" style="flex:1;min-width:210px">'+
    '<button class="btn teal" onclick="imgPull()">拉取</button><button class="btn ghost" onclick="imgSearch()">搜索 Docker Hub</button></div>'+
    '<div id="searchres"></div><pre class="log" id="pullbox" style="display:none;height:24vh;margin-top:14px"></pre></div>'+
    (list.length?'<div class="tblwrap"><table><colgroup><col><col style="width:110px"><col style="width:110px"><col style="width:152px"></colgroup>'+
    "<thead><tr><th>镜像</th><th>大小</th><th>创建</th><th style='text-align:right'>操作</th></tr></thead><tbody>"+rows+"</tbody></table></div>"
    :'<div class="card empty">还没有镜像，先拉取一个。</div>');
}
function checkImageUpdates(){
  var prog=function(job){
    var b=document.getElementById("imgcheckbtn");
    if(b){b.disabled=true;b.innerHTML='<span class="spin"></span> 检查中 '+job.done+"/"+job.total+(job.updates?" · 发现 "+job.updates+" 个更新":"")}
  };
  var btn=document.getElementById("imgcheckbtn");
  if(btn){btn.disabled=true;btn.innerHTML='<span class="spin"></span> 启动检查…'}
  post("/api/images/check-updates",{refs:[]}).then(function(job){
    prog(job);
    pollCheck("images",function(done){
      var list=done.results||[];
      setImgUpdates(list);imgCheckKnown=true;
      lastCheckAt=done.finishedAt||lastCheckAt;nav();updateOverviewCounts();
      var n=list.filter(function(u){return u.imageUpdate}).length;
      var err=list.filter(function(u){return u.status==="error"}).length;
      var unk=list.filter(function(u){return u.status==="unknown"}).length;
      toast("检查完成："+n+" 个镜像有新版本"+(err?"，"+err+" 个检查失败（行里标了原因）":"")+(unk?"，"+unk+" 个无法检查":""));
      if(cur==="images")drawImages();
    },prog);
  }).catch(function(e){alert("启动检查失败："+e.message);if(cur==="images")drawImages()});
}
function imgPullUpdate(tag){
  toast("正在拉取新镜像 "+tag+" …");
  pullRef(tag).then(function(){
    delete imgUpdateMap[imgRefKey(tag)];nav();
    toast("新镜像已拉取；使用它的容器需到容器页点「应用新镜像」重建后生效");
    render();
  }).catch(function(e){alert("拉取更新失败："+e.message)});
}
function pullAllImageUpdates(){
  var seen={},tags=[];
  Object.keys(imgUpdateMap).forEach(function(k){var u=imgUpdateMap[k];
    if(u.imageUpdate&&u.name&&!seen[u.name]){seen[u.name]=1;tags.push(u.name)}});
  if(!tags.length)return;
  if(!confirm("全部拉取 "+tags.length+" 个镜像更新？\n\n只拉取镜像，不动容器；拉完到容器页逐个或全部应用新镜像。"))return;
  var done=0,failed=[];
  (function next(){
    if(done>=tags.length){
      toast("全部拉取完成：成功 "+(tags.length-failed.length)+"，失败 "+failed.length+"；去容器页应用新镜像");
      if(failed.length)alert("以下拉取失败：\n"+failed.join("\n"));
      nav();render();return;
    }
    toast("拉取中（"+(done+1)+"/"+tags.length+"）"+tags[done]);
    pullRef(tags[done]).then(function(){delete imgUpdateMap[imgRefKey(tags[done])];done++;next()})
    .catch(function(e){failed.push(tags[done]+": "+e.message);done++;next()});
  })();
}
function imgMenu(ev,id,tag){
  showMenu(ev,[
    {label:"检查镜像更新",icon:ICONS.restart,fn:"checkImageUpdates()"},
    {label:"拉取更新",icon:ICONS.down,fn:"imgPullUpdate('"+tag+"')"},
    {sep:true},
    {label:"详情",icon:ICONS.info,fn:"imgInspect('"+id+"')"},
    {label:"构建历史",icon:ICONS.logs,fn:"imgHistory('"+id+"')"},
    {label:"打标签",icon:ICONS.tag,fn:"imgTag('"+id+"','"+tag+"')"},
    {label:"推送到仓库",icon:ICONS.up,fn:"imgPush('"+tag+"')"},
    {label:"导出 tar",icon:ICONS.down,fn:"location.href=BASE+'/api/images/export?id="+encodeURIComponent(id)+"'"},
    {sep:true},
    {label:"删除镜像",icon:ICONS.trash,danger:true,fn:"imgRemove('"+id+"','"+tag+"')"},
  ]);
}
function streamBox(url,body,boxId,onDone){
  var box=document.getElementById(boxId);box.style.display="block";box.textContent="";
  fetch(BASE+url,{method:"POST",headers:{"Content-Type":"application/json"},body:typeof body==="string"?body:JSON.stringify(body)})
  .then(function(r){var reader=r.body.getReader(),dec=new TextDecoder(),buf="";
    (function pump(){reader.read().then(function(res){
      if(res.done){if(onDone)onDone();return}
      buf+=dec.decode(res.value,{stream:true});
      var parts=buf.split("\n");buf=parts.pop();
      parts.forEach(function(line){
        if(!line.trim())return;
        try{var j=JSON.parse(line);
          if(j.error)box.textContent+="错误: "+j.error+"\n";
          else if(j.stream)box.textContent+=j.stream;
          else box.textContent+=(j.id?j.id+" ":"")+(j.status||"")+(j.progress?" "+j.progress:"")+"\n";
        }catch(e){box.textContent+=line+"\n"}
      });
      box.scrollTop=box.scrollHeight;pump();
    })})()}).catch(function(e){box.textContent+="失败: "+e.message});
}
function imgPull(){
  var ref=val("pullref");if(!ref)return;
  streamBox("/api/images/pull",{ref:ref},"pullbox",function(){toast("拉取完成");setTimeout(render,700)});
}
function imgSearch(){
  var q=val("pullref");if(!q){alert("先输入搜索关键词");return}
  api("/api/images/search?q="+encodeURIComponent(q)).then(function(list){
    document.getElementById("searchres").innerHTML='<div style="margin-top:12px">'+(list||[]).slice(0,12).map(function(x){
      return '<div class="row" style="padding:7px 0;border-bottom:1px solid var(--line2)"><b>'+esc(x.name)+"</b>"+
      (x.is_official?'<span class="tag ok">官方</span>':"")+'<span class="mut small">★ '+x.star_count+"</span>"+
      '<span class="mut" style="flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" title="'+esc(x.description||"")+'">'+esc(x.description||"")+"</span>"+
      '<button class="btn ghost" onclick="document.getElementById(\'pullref\').value=\''+esc(x.name)+":latest';imgPull()\">拉取</button></div>";
    }).join("")+"</div>";
  }).catch(function(e){alert(e.message)});
}
function imgRemove(id,tag){
  if(!confirm("确定删除镜像「"+tag+"」？"))return;
  post("/api/images/action",{ID:id,Action:"remove",Name:tag}).then(render).catch(function(e){alert(e.message)});
}
function imgTag(id,tag){
  var t=prompt("新标签（仓库名:标签）",tag);if(!t)return;
  var i=t.lastIndexOf(":");
  post("/api/images/tag",{ID:id,Repo:i>0?t.slice(0,i):t,Tag:i>0?t.slice(i+1):"latest"})
  .then(function(){toast("已打标签 "+t);render()}).catch(function(e){alert(e.message)});
}
function imgPush(tag){
  if(!confirm("推送镜像「"+tag+"」到仓库？需先在「设置 → 镜像仓库」添加对应凭据。"))return;
  var box=document.getElementById("pullbox");box.style.display="block";
  streamBox("/api/images/push",{ref:tag},"pullbox",function(){toast("推送结束")});
}
function imgImport(input){
  var f=input.files[0];if(!f)return;
  toast("导入中："+f.name);
  fetch(BASE+"/api/images/import",{method:"POST",body:f}).then(function(r){return r.text()})
  .then(function(t){toast("导入完成");render()}).catch(function(e){alert(e.message)});
}
function imgBuildModal(){
  showModal("<h2>构建镜像</h2><div class='sub mut'>粘贴 Dockerfile 内容构建（无构建上下文文件）。</div>"+
  "<label>镜像标签</label><input id='btag' style='width:100%' placeholder='myapp:latest'>"+
  "<label>Dockerfile</label><textarea id='bfile' rows='10' placeholder='FROM alpine:latest&#10;CMD [\"sh\"]'></textarea>"+
  '<pre class="log" id="buildbox" style="display:none;height:22vh;margin-top:12px"></pre>'+
  '<div class="row" style="margin-top:16px"><button class="btn teal" onclick="doBuild()">构建</button><button class="btn ghost" onclick="closeModal()">关闭</button></div>');
}
function doBuild(){
  if(!val("btag")){alert("标签必填");return}
  streamBox("/api/images/build",{dockerfile:document.getElementById("bfile").value,tag:val("btag")},"buildbox",
    function(){toast("构建结束")});
}
function imgInspect(id){
  api("/api/images/inspect?id="+encodeURIComponent(id)).then(function(d){
    expandUnder("img-"+id,'<h1>镜像详情</h1><div class="card" style="margin-top:14px"><dl class="kv">'+
    "<dt>标签</dt><dd>"+esc((d.RepoTags||[]).join(", "))+"</dd><dt>Digest</dt><dd class=mono>"+esc((d.RepoDigests||[]).join(", ")||"-")+"</dd>"+
    "<dt>架构</dt><dd>"+esc(d.Architecture)+"/"+esc(d.Os)+"</dd><dt>大小</dt><dd>"+size(d.Size)+"</dd>"+
    "<dt>层数</dt><dd>"+((d.RootFS||{}).Layers||[]).length+"</dd>"+
    "<dt>入口</dt><dd class=mono>"+esc(((d.Config||{}).Entrypoint||[]).join(" "))+"</dd>"+
    "<dt>命令</dt><dd class=mono>"+esc(((d.Config||{}).Cmd||[]).join(" "))+"</dd></dl></div>");
  }).catch(function(e){alert(e.message)});
}
function imgHistory(id){
  api("/api/images/history?id="+encodeURIComponent(id)).then(function(list){
    expandUnder("img-"+id,'<h1>构建历史</h1><div class="card" style="margin-top:14px">'+
    (list||[]).map(function(x){return '<div class="row" style="padding:6px 0;border-bottom:1px solid var(--line2)"><span class="mono mut">'+esc((x.Id||"").replace("sha256:","").slice(0,12))+'</span><span style="flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" title="'+esc(x.CreatedBy||"")+'">'+esc(x.CreatedBy||"")+"</span><b>"+size(x.Size)+"</b></div>"}).join("")+"</div>");
  }).catch(function(e){alert(e.message)});
}
/* ---- Compose ---- */
function pgCompose(){
  Promise.all([api("/api/compose"),api("/api/compose/projects")]).then(function(res){
    var list=res[0],saved=res[1];
    var savedMap={},savedEnv={};saved.forEach(function(p){savedMap[p.name]=p.yaml;savedEnv[p.name]=p.env||""});
    var html=phead("Compose 项目","按标签分组整组管理；可粘贴、从电脑上传或从 NAS 选择 YAML 直接部署",
      '<button class="btn teal" onclick="composeDeployModal()">+ 部署 YAML</button>');
    if(!list.length&&!saved.length)html+='<div class="card empty">还没有 Compose 项目。点「部署 YAML」粘贴、上传或从 NAS 选择 docker-compose.yml 即可部署。</div>';
    list.forEach(function(p){
      html+='<div class="card"><div class="row"><h2 style="margin:0">'+esc(p.name)+'</h2>'+
      '<span class="tag '+(p.running?"ok":"")+'">'+p.running+"/"+p.containers.length+" 运行中</span>"+
      (savedMap[p.name]?'<span class="tag">已保存 YAML</span>':"")+'<span style="flex:1"></span>'+
      (savedMap[p.name]?'<button class="btn ghost" onclick="composeDeployModal(\''+esc(p.name)+"')\">编辑 / 重新部署</button>":"")+
      '<button class="btn ghost" onclick="composeAct(\''+esc(p.name)+"\','start')\">启动</button>"+
      '<button class="btn ghost" onclick="composeAct(\''+esc(p.name)+"\','restart')\">重启</button>"+
      '<button class="btn ghost" onclick="composeAct(\''+esc(p.name)+"\','stop')\">停止</button>"+
      '<button class="btn ghost" style="color:var(--red2)" onclick="composeDelete(\''+esc(p.name)+"')\">删除项目</button></div>"+
      '<div style="margin-top:10px">'+p.containers.map(function(c){
        return '<div class="row" style="padding:6px 0;border-bottom:1px solid var(--line2)"><span class="dot '+stateInfo(c.State)[2]+'"></span><b>'+esc(c.service||c.name)+"</b>"+
        '<span class="mut">'+esc(c.name)+'</span><span class="mut" style="flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" title="'+esc(c.Image)+'">'+esc(imgLabel(c))+"</span>"+stateTag(c.State)+"</div>";
      }).join("")+"</div></div>";
    });
    saved.filter(function(p){return !list.some(function(x){return x.name===p.name})}).forEach(function(p){
      html+='<div class="card"><div class="row"><h2 style="margin:0">'+esc(p.name)+'</h2><span class="tag">已保存，未运行</span><span style="flex:1"></span>'+
      '<button class="btn ghost" onclick="composeDeployModal(\''+esc(p.name)+"')\">部署</button>"+
      '<button class="btn ghost" style="color:var(--red2)" onclick="composeDelete(\''+esc(p.name)+"')\">删除</button></div></div>";
    });
    document.getElementById("app").innerHTML=html;
    window._savedCompose=savedMap;window._savedComposeEnv=savedEnv;
  }).catch(fail);
}
function composeAct(p,a){
  post("/api/compose/action",{Project:p,Action:a}).then(function(){toast(p+" "+a+" 完成");render()}).catch(function(e){alert(e.message)});
}
function composeDelete(p){
  if(!confirm("删除 Compose 项目「"+p+"」？将删除其全部容器和保存的 YAML（卷数据保留）。"))return;
  post("/api/compose/delete",{project:p}).then(function(){toast("项目已删除");render()}).catch(function(e){alert(e.message)});
}
function composeDeployModal(name){
  var yaml=name&&window._savedCompose?window._savedCompose[name]:"";
  var env=name&&window._savedComposeEnv?window._savedComposeEnv[name]:"";
  showModal("<h2>部署 Compose 项目</h2><div class='sub mut'>支持常用字段：image / container_name / ports / volumes / environment / env_file / restart / command / depends_on（不支持 build:，请先构建镜像）。重新部署会重建同名容器，卷保留。</div>"+
  "<label>项目名</label><input id='cpname' style='width:100%' placeholder='如 blog' value='"+esc(name||"")+"'>"+
  "<label>docker-compose.yml（粘贴、从电脑上传，或从 NAS 选择）</label>"+
  '<div class="row" style="margin-bottom:8px"><label class="btn ghost" style="margin:0">从电脑选择<input type="file" accept=".yml,.yaml,text/yaml,application/x-yaml" style="display:none" onchange="composeFile(this,\'cpyaml\')"></label>'+
  '<button class="btn ghost" onclick="nasPick(\'cpyaml\',\'yaml\')">从 NAS 选择</button>'+
  '<span class="mut small" id="cpyaml-file"></span></div>'+
  "<textarea id='cpyaml' rows='13' placeholder='services:&#10;  web:&#10;    image: nginx:latest&#10;    ports:&#10;      - \"8080:80\"&#10;    restart: unless-stopped'>"+esc(yaml)+"</textarea>"+
  "<label>.env（可选：粘贴、从电脑上传或从 NAS 选择，YAML 里 ${变量} 会替换，env_file 服务整表注入）</label>"+
  '<div class="row" style="margin-bottom:8px"><label class="btn ghost" style="margin:0">从电脑选择<input type="file" accept=".env,text/plain" style="display:none" onchange="composeFile(this,\'cpenv\')"></label>'+
  '<button class="btn ghost" onclick="nasPick(\'cpenv\',\'env\')">从 NAS 选择</button>'+
  '<span class="mut small" id="cpenv-file"></span></div>'+
  "<textarea id='cpenv' rows='4' placeholder='TAG=latest&#10;DB_PASSWORD=secret'>"+esc(env)+"</textarea>"+
  '<label style="font-weight:400"><input type="checkbox" id="cppull" checked> 部署前拉取最新镜像</label>'+
  '<div class="row" style="margin-top:14px"><button class="btn teal" onclick="doComposeDeploy()">部署</button><button class="btn ghost" onclick="closeModal()">取消</button></div>',true);
}
/* 选中文件（电脑上传或 NAS）读入编辑框，可再改再部署 */
function composeLoaded(targetId,content,label,fileName,parentDir){
  document.getElementById(targetId).value=content;
  var tag=document.getElementById(targetId+"-file");
  if(tag)tag.textContent="已载入 "+label+"（可继续编辑）";
  if(targetId==="cpyaml"){
    var nameEl=document.getElementById("cpname");
    if(nameEl&&!nameEl.value){
      var base=fileName.replace(/\.(yml|yaml)$/i,"").replace(/^(docker-)?compose[._-]?/i,"");
      if(!base&&parentDir)base=parentDir; /* docker-compose.yml 用所在目录名当项目名 */
      if(base)nameEl.value=base.replace(/[^A-Za-z0-9_.-]/g,"-");
    }
  }
  toast("已载入 "+fileName);
}
function composeFile(input,targetId){
  var f=input.files&&input.files[0];if(!f)return;
  var reader=new FileReader();
  reader.onload=function(){composeLoaded(targetId,String(reader.result||""),f.name,f.name,"")};
  reader.onerror=function(){alert("读取文件失败："+f.name)};
  reader.readAsText(f);
  input.value="";
}
/* ---- NAS 文件选择：独立浮层，部署弹窗内容不丢 ---- */
var nasState={target:"cpyaml",kind:"yaml",path:"",entries:[]};
function nasPick(targetId,kind){
  nasState={target:targetId,kind:kind,path:window._nasLast||"",entries:[]};
  var d=document.createElement("div");
  d.id="nasroot";
  d.innerHTML='<div class="overlay nasoverlay" onclick="if(event.target===this)nasClose()"><div class="modal wide">'+
  '<button class="x" onclick="nasClose()">×</button>'+
  "<h2>从 NAS 选择"+(kind==="env"?" .env 文件":" YAML 文件")+"</h2>"+
  '<div class="sub mut">只显示目录和 '+(kind==="env"?".env":".yml / .yaml")+' 文件，选中读入编辑框，可改再部署。</div>'+
  '<div id="nasbody"><div class="nasempty"><span class="spin"></span> 加载中…</div></div></div></div>';
  document.body.appendChild(d);
  nasLoad(nasState.path);
}
function nasClose(){var d=document.getElementById("nasroot");if(d)d.remove()}
function nasLoad(path){
  api("/api/nas/list?kind="+nasState.kind+"&path="+encodeURIComponent(path||"")).then(function(res){
    nasState.path=res.path;nasState.entries=res.entries||[];window._nasLast=res.path;
    var crumbs='<a onclick="nasLoad(\'/\')">/</a>',acc="";
    res.path.split("/").filter(Boolean).forEach(function(seg){
      acc+="/"+seg;
      crumbs+='<span class="sep">›</span><a onclick="nasLoad(\''+esc(acc)+'\')">'+esc(seg)+"</a>";
    });
    var roots=(res.roots||[]).map(function(rt){
      return '<button class="chip'+(rt===res.path?" on":"")+'" onclick="nasLoad(\''+esc(rt)+'\')">'+esc(rt)+"</button>";
    }).join("");
    document.getElementById("nasbody").innerHTML=
    '<div class="nasroots">'+roots+"</div>"+
    '<div class="row"><input id="nasq" placeholder="在当前目录筛选" style="flex:1;min-width:140px" oninput="nasRender()">'+
    (res.parent?'<button class="btn ghost" onclick="nasLoad(\''+esc(res.parent)+'\')">↑ 上级</button>':"")+"</div>"+
    '<div class="nascrumbs">'+crumbs+"</div>"+
    '<div class="naslist" id="naslist"></div>'+
    (res.truncated?'<div class="mut small" style="margin-top:7px">条目过多，只显示前 500 个，请进子目录或筛选。</div>':"");
    nasRender();
  }).catch(function(e){
    document.getElementById("nasbody").innerHTML='<div class="err">'+esc(e.message)+'</div>'+
    '<button class="btn ghost" onclick="nasLoad(\'\')">回到默认位置</button>';
  });
}
function nasRender(){
  var q=(document.getElementById("nasq").value||"").toLowerCase();
  var rows=nasState.entries.filter(function(e){return !q||e.name.toLowerCase().indexOf(q)>=0}).map(function(e){
    if(e.isDir)return '<button class="nasrow" onclick="nasLoad(\''+esc(e.path)+'\')"><span class="ic"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="#f5a623" stroke-width="2"><path d="M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v9a2 2 0 01-2 2H5a2 2 0 01-2-2z"/></svg></span><span class="nm">'+esc(e.name)+'</span><span class="meta">›</span></button>';
    return '<button class="nasrow" onclick="nasChoose(\''+esc(e.path)+'\')"><span class="ic"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="#2f7cf6" stroke-width="2"><path d="M6 3h9l4 4v14H6z"/><path d="M9 12h7M9 16h7"/></svg></span><span class="nm">'+esc(e.name)+'</span><span class="meta">'+size(e.size)+(e.modTime?'<span class="mdate"> · '+esc(e.modTime)+"</span>":"")+"</span></button>";
  }).join("");
  document.getElementById("naslist").innerHTML=rows||
  '<div class="nasempty">这个目录里没有'+(nasState.kind==="env"?" .env":" .yml/.yaml")+' 文件。<br>进子目录看看，或换上面的快捷入口。</div>';
}
function nasChoose(path){
  api("/api/nas/read?kind="+nasState.kind+"&path="+encodeURIComponent(path)).then(function(d){
    var parts=d.path.split("/").filter(Boolean);
    composeLoaded(nasState.target,d.content,d.path,d.name,parts.length>1?parts[parts.length-2]:"");
    nasClose();
  }).catch(function(e){alert("读取失败："+e.message)});
}
function doComposeDeploy(){
  var name=val("cpname");if(!name){alert("项目名必填");return}
  if(!document.getElementById("cpyaml").value.trim()){alert("请粘贴 YAML，或从电脑/NAS 选择 YAML 文件");return}
  toast("部署中（拉取镜像可能需要一会）…");
  post("/api/compose/deploy",{project:name,yaml:document.getElementById("cpyaml").value,
    env:document.getElementById("cpenv").value,pull:document.getElementById("cppull").checked})
  .then(function(d){closeModal();toast("部署完成");alert(d.steps.join("\n"));render()})
  .catch(function(e){alert("部署失败："+e.message)});
}
/* ---- 卷 ---- */
function pgVolumes(){
  api("/api/volumes").then(function(list){
    var rows=list.map(function(v){
      return "<tr data-key='vol-"+esc(v.Name)+"'><td class='c-name'><div class='cellmain' title='"+esc(v.Name)+"'>"+esc(v.Name)+"</div></td>"+
      "<td class='c-meta'>"+esc(v.Driver)+"</td>"+
      "<td class='c-hide mono mut' title='"+esc(v.Mountpoint)+"'>"+esc(v.Mountpoint)+"</td>"+
      "<td class='c-meta'>"+(v.UsageData&&v.UsageData.Size>=0?size(v.UsageData.Size):"-")+"</td>"+
      "<td class='c-acts'><div class='acts'>"+
      '<button class="ibtn" title="详情" onclick="volInspect(\''+esc(v.Name)+"')\">"+ICONS.info+"</button>"+
      '<button class="ibtn danger" title="删除" onclick="volRemove(\''+esc(v.Name)+"')\">"+ICONS.trash+"</button></div></td></tr>";
    }).join("");
    document.getElementById("app").innerHTML=
    phead("卷","共 "+list.length+" 个",'<button class="btn ghost" onclick="pruneAsk(\'volumes\')">清理未用卷</button>')+
    '<div class="card"><div class="row"><input id="volname" placeholder="新卷名称" style="flex:1;min-width:180px;max-width:340px"><button class="btn teal" onclick="volCreate()">创建卷</button></div></div>'+
    (list.length?'<div class="tblwrap"><table><colgroup><col style="width:30%"><col style="width:100px"><col><col style="width:100px"><col style="width:86px"></colgroup>'+
    "<thead><tr><th>名称</th><th>驱动</th><th>挂载点</th><th>占用</th><th style='text-align:right'>操作</th></tr></thead><tbody>"+rows+"</tbody></table></div>"
    :'<div class="card empty">还没有卷。</div>');
  }).catch(fail);
}
function volCreate(){var n=val("volname");if(!n)return;
  post("/api/volumes/action",{Name:n,Action:"create"}).then(render).catch(function(e){alert(e.message)})}
function volRemove(n){if(!confirm("确定删除卷「"+n+"」？卷内数据将丢失。"))return;
  post("/api/volumes/action",{Name:n,Action:"remove"}).then(render).catch(function(e){alert(e.message)})}
function volInspect(n){
  api("/api/volumes/inspect?name="+encodeURIComponent(n)).then(function(d){
    expandUnder("vol-"+n,'<h1>'+esc(d.Name)+'</h1><div class="card" style="margin-top:14px"><dl class="kv">'+
    "<dt>驱动</dt><dd>"+esc(d.Driver)+"</dd><dt>挂载点</dt><dd class=mono>"+esc(d.Mountpoint)+"</dd>"+
    "<dt>创建时间</dt><dd>"+esc(d.CreatedAt||"-")+"</dd><dt>标签</dt><dd class=mono>"+esc(JSON.stringify(d.Labels||{}))+"</dd></dl></div>");
  }).catch(function(e){alert(e.message)});
}
/* ---- 网络 ---- */
function pgNetworks(){
  api("/api/networks").then(function(list){
    var rows=list.map(function(n){
      var conts=Object.keys(n.Containers||{}).length;
      return "<tr data-key='net-"+n.Id+"'><td class='c-name'><div class='cellmain' title='"+esc(n.Name)+"'>"+esc(n.Name)+"</div><div class='cellsub mono'>"+esc(n.Id.slice(0,12))+"</div></td>"+
      "<td class='c-meta'>"+esc(n.Driver)+"</td><td class='c-hide'>"+esc(n.Scope)+"</td><td class='c-meta'>"+conts+"</td>"+
      "<td class='c-acts'><div class='acts'>"+
      '<button class="ibtn" title="详情" onclick="netInspect(\''+n.Id+"')\">"+ICONS.info+"</button>"+
      '<button class="ibtn danger" title="删除" onclick="netRemove(\''+n.Id+"','"+esc(n.Name)+"')\">"+ICONS.trash+"</button></div></td></tr>";
    }).join("");
    document.getElementById("app").innerHTML=
    phead("网络","共 "+list.length+" 个",'<button class="btn ghost" onclick="pruneAsk(\'networks\')">清理未用网络</button>')+
    '<div class="card"><div class="row"><input id="netname" placeholder="新网络名称" style="flex:1;min-width:160px;max-width:300px">'+
    '<select id="netdriver"><option>bridge</option><option>host</option><option>macvlan</option><option>none</option></select>'+
    '<button class="btn teal" onclick="netCreate()">创建网络</button></div></div>'+
    '<div class="tblwrap"><table><colgroup><col><col style="width:110px"><col style="width:90px"><col style="width:80px"><col style="width:86px"></colgroup>'+
    "<thead><tr><th>名称</th><th>驱动</th><th>范围</th><th>容器数</th><th style='text-align:right'>操作</th></tr></thead><tbody>"+rows+"</tbody></table></div>"+
    "";
  }).catch(fail);
}
function netCreate(){var n=val("netname");if(!n)return;
  post("/api/networks/action",{Name:n,Driver:document.getElementById("netdriver").value,Action:"create"}).then(render).catch(function(e){alert(e.message)})}
function netRemove(id,n){if(!confirm("确定删除网络「"+n+"」？"))return;
  post("/api/networks/action",{ID:id,Name:n,Action:"remove"}).then(render).catch(function(e){alert(e.message)})}
function netInspect(id){
  Promise.all([api("/api/networks/inspect?id="+id),api("/api/containers")]).then(function(res){
    var d=res[0],all=res[1];
    var connected=d.Containers||{};
    var conts=Object.keys(connected).map(function(k){
      var c=connected[k];
      return '<div class="row" style="padding:5px 0"><b>'+esc(c.Name)+'</b><span class="mut mono">'+esc(c.IPv4Address)+'</span><span style="flex:1"></span>'+
      '<button class="btn ghost" onclick="netConnect(\''+id+"','"+k+"','disconnect')\">断开</button></div>";
    }).join("")||'<span class="mut">无连接的容器</span>';
    var options=all.filter(function(c){return !connected[c.Id]}).map(function(c){
      return '<option value="'+c.Id+'">'+esc(c.name)+"</option>"}).join("");
    var ipam=((d.IPAM||{}).Config||[]).map(function(c){return esc(c.Subnet||"")+" 网关 "+esc(c.Gateway||"")}).join("<br>")||"-";
    expandUnder("net-"+id,'<h1>'+esc(d.Name)+'</h1><div class="card" style="margin-top:14px"><dl class="kv">'+
    "<dt>驱动</dt><dd>"+esc(d.Driver)+"</dd><dt>IPAM</dt><dd>"+ipam+"</dd></dl>"+
    "<h2 style='margin-top:16px'>连接的容器</h2>"+conts+
    (options?'<div class="row" style="margin-top:12px"><select id="netcont" style="flex:1;max-width:320px">'+options+'</select>'+
    '<button class="btn teal" onclick="netConnect(\''+id+"',document.getElementById('netcont').value,'connect')\">连接容器</button></div>":"")+"</div>");
  }).catch(function(e){alert(e.message)});
}
function netConnect(netId,contId,action){
  post("/api/networks/connect",{networkId:netId,containerId:contId,action:action})
  .then(function(){toast(action==="connect"?"已连接":"已断开");netInspect(netId)}).catch(function(e){alert(e.message)});
}
/* ---- 事件/审计 ---- */
function pgEvents(){
  Promise.all([api("/api/events"),api("/api/audit")]).then(function(res){
    var ev=res[0],au=res[1];
    var auRows=au.map(function(a){
      return "<tr><td class='c-meta mut'>"+esc(a.time)+"</td><td class='c-hide'>"+esc(a.actor)+"</td><td class='c-name'><div class='cellmain'>"+esc(a.action)+"</div><div class='cellsub'>"+esc(a.target)+"</div></td>"+
      "<td class='c-meta'>"+(a.result==="成功"?'<span class="tag ok">成功</span>':'<span class="tag bad" title="'+esc(a.result)+'">失败</span>')+"</td></tr>";
    }).join("");
    var evRows=ev.map(function(e){
      var a=e.Actor||{};
      return "<tr><td class='c-meta mut'>"+dtShort(e.time)+"</td><td class='c-hide'>"+esc(e.Type)+"</td><td class='c-name'><div class='cellmain'>"+esc(e.Action)+"</div><div class='cellsub'>"+esc((a.Attributes||{}).name||(a.ID||"").slice(0,12))+"</div></td></tr>";
    }).join("");
    document.getElementById("app").innerHTML=phead("事件 / 审计","墨舱写操作审计 + Docker 最近 24 小时事件")+
    "<h2 style='font-size:15px'>操作审计</h2>"+(au.length?'<div class="tblwrap"><table><colgroup><col style="width:150px"><col style="width:22%"><col><col style="width:80px"></colgroup>'+
    "<thead><tr><th>时间</th><th>操作者</th><th>操作</th><th>结果</th></tr></thead><tbody>"+auRows+"</tbody></table></div>"
    :'<div class="card empty">暂无操作记录。</div>')+
    "<h2 style='font-size:15px;margin-top:20px'>Docker 事件</h2>"+(ev.length?'<div class="tblwrap"><table><colgroup><col style="width:110px"><col style="width:110px"><col></colgroup>'+
    "<thead><tr><th>时间</th><th>类型</th><th>动作 / 对象</th></tr></thead><tbody>"+evRows+"</tbody></table></div>"
    :'<div class="card empty">最近 24 小时无事件。</div>');
  }).catch(fail);
}
/* ---- 设置 ---- */
function pgSettings(){
  Promise.all([api("/api/settings"),api("/api/registries"),api("/api/settings/proxy")]).then(function(res){
    var d=res[0],regs=res[1],px=res[2];
    var regRows=regs.map(function(rg){
      return '<div class="row" style="padding:8px 0;border-bottom:1px solid var(--line2)"><b>'+esc(rg.server||"Docker Hub")+"</b>"+
      '<span class="mut">'+esc(rg.username)+'</span><span style="flex:1"></span>'+
      '<button class="btn ghost" onclick="regRemove(\''+esc(rg.server)+"','"+esc(rg.username)+"')\">删除</button></div>";
    }).join("")||'<div class="mut">尚未添加仓库凭据。私有镜像拉取/升级检查需要先添加。</div>';
    document.getElementById("app").innerHTML=phead("设置","当前操作者："+esc(d.actor)+"（经飞牛网关）")+
    '<div class="card"><h2>代理配置</h2>'+
    '<label class="row" style="cursor:pointer"><input type="checkbox" id="pxenabled" style="width:20px;height:20px"'+(px.enabled?" checked":"")+'> 启用代理（镜像检查与拉取经代理）</label>'+
    "<label>代理地址（http / https / socks5，可带用户名密码）</label><input id='pxurl' style='width:100%' placeholder='如 http://192.168.1.10:7891 或 socks5://192.168.1.10:7891' value='"+esc(px.url||"")+"'>"+
    '<div class="row" style="margin-top:14px"><button class="btn teal" onclick="proxySave()">保存</button>'+
    '<button class="btn ghost" onclick="proxyTest()">测试连接</button><span class="mut small" id="pxmsg"></span></div>'+
    '<p class="mut small" style="line-height:1.8">启用后：镜像更新检查经代理直连仓库；拉取由墨舱经代理下载后导入 Docker。关闭则走原镜像加速链。代理密码保存后打码显示，改地址时保留 **** 即不改密码。</p></div>'+
    '<div class="card"><h2>镜像仓库凭据</h2>'+regRows+
    '<div class="f2"><div><label>仓库地址（Docker Hub 留空）</label><input id="rgserver" style="width:100%" placeholder="如 ghcr.io / registry.example.com"></div>'+
    '<div><label>用户名</label><input id="rguser" style="width:100%"></div></div>'+
    "<label>密码 / 访问令牌</label><input id='rgpw' type='password' style='width:100%'>"+
    '<div class="row" style="margin-top:14px"><button class="btn teal" onclick="regAdd()">验证并保存</button>'+
    '<span class="mut small">保存前会向仓库验证登录；凭据仅存本机数据目录（600 权限），不回显。</span></div></div>'+
    '<div class="card"><h2>运行状态</h2><dl class="kv">'+
    "<dt>访问方式</dt><dd>飞牛统一网关（无 TCP 端口）</dd>"+
    "<dt>Docker Socket</dt><dd class=mono>"+esc(d.socket)+"</dd></dl>"+
    '<p class="mut">无需应用密码：仅飞牛管理员可经统一网关进入，普通用户看不到入口、直接访问也会被拒绝。</p></div>'+
    '<div class="card"><h2>安全说明</h2><p class="mut" style="margin:0;line-height:1.9">'+
    "墨舱通过 Docker Socket 管理容器，等同整机最高权限。仅飞牛管理员可经统一网关进入，应用不监听任何 TCP 端口。"+
    "手机上可把本页「添加到主屏幕」全屏使用，功能与电脑一致。</p></div>";
  }).catch(fail);
}
function proxySave(){
  post("/api/settings/proxy",{action:"save",enabled:document.getElementById("pxenabled").checked,url:val("pxurl")})
  .then(function(){toast("代理配置已保存");render()}).catch(function(e){alert(e.message)});
}
function proxyTest(){
  var m=document.getElementById("pxmsg");m.textContent="测试中…";
  post("/api/settings/proxy",{action:"test",enabled:document.getElementById("pxenabled").checked,url:val("pxurl")})
  .then(function(r){m.textContent=r.message}).catch(function(e){m.textContent=e.message});
}
function regAdd(){
  post("/api/registries",{action:"add",server:val("rgserver"),username:val("rguser"),password:document.getElementById("rgpw").value})
  .then(function(){toast("仓库凭据已保存");render()}).catch(function(e){alert(e.message)});
}
function regRemove(server,user){
  if(!confirm("删除仓库凭据 "+(server||"Docker Hub")+" / "+user+"？"))return;
  post("/api/registries",{action:"remove",server:server,username:user}).then(render).catch(function(e){alert(e.message)});
}
if(location.hash){var hp=location.hash.slice(1);if(PAGES.some(function(x){return x[0]===hp}))cur=hp}
nav();render();
</script></body></html>`
