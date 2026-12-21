'use strict';
const $ = id => document.getElementById(id);
const icons = {
  lock:'M5 10h14v11H5z M8 10V7a4 4 0 0 1 8 0v3 M12 15v2',
  plus:'M5 12h14M12 5v14', arrow:'M4 12h16m-6-6 6 6-6 6',
  route:'M8 6h9a3 3 0 0 1 0 6H7a3 3 0 0 0 0 6h9 M8 6a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0 M21 18a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0',
  refresh:'M20 10a8 8 0 1 0-2 8M20 4v6h-6',
  search:'M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0M15 15l6 6',
  edit:'M4 16 16 4l4 4-12 12-5 1zM13 7l4 4',
  remove:'M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7',
  exact:'M22 12A10 10 0 1 1 2 12a10 10 0 1 1 20 0M2 12h20M12 2c-6 5-6 15 0 20 6-5 6-15 0-20',
  wild:'M12 3v18M4 7l16 10M4 17 20 7'
};
function icon(name){
  return '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="'+icons[name]+'"/></svg>';
}
document.querySelectorAll('[data-icon]').forEach(el=>el.innerHTML=icon(el.dataset.icon));
const en=localStorage.lang==='en', t=(ru,english)=>en?english:ru;
document.documentElement.lang=t('ru','en');
document.querySelectorAll('[data-t]').forEach(el=>el.textContent=el.dataset.t.split('|')[+en]);
$('lang').textContent=t('EN','RU');
$('lang').onclick=()=>{localStorage.lang=t('en','ru');location.reload()};
$('token').placeholder=t('Токен доступа','Access token');
$('filter').placeholder=t('Поиск домена','Search domains');
let state,tab='all',page=0,editIndex,removing,notification;
let key=sessionStorage.getItem('panel')||'';
const pageSize=8;
function toast(text){
  clearTimeout(notification);
  $('notice').textContent=text;
  $('notice').hidden=false;
  notification=setTimeout(()=>$('notice').hidden=true,3800);
}
function logout(){
  sessionStorage.removeItem('panel');
  location.reload();
}
async function api(path,body){
  const headers={Authorization:'Bearer '+key};
  const options={headers,signal:AbortSignal.timeout(12000)};
  if(body){
    options.method='PUT';
    headers['Content-Type']='application/json';
    options.body=JSON.stringify(body);
  }
  const response=await fetch('/api/'+path,options);
  if(response.status===401 && state) logout();
  if(!response.ok)throw response.status;
  return response.json();
}
const offline=t('Нет связи с панелью','Cannot reach the panel');
async function login(){
  try{
    state=await api('rules');
    sessionStorage.setItem('panel',key);
    $('token').value='';
    $('login').hidden=true;
    $('dashboard').hidden=$('logout').hidden=false;
    render();
    refresh();
  }catch(e){
    sessionStorage.removeItem('panel');
    $('loginError').textContent=e===401?t('Неверный токен','Invalid token'):offline;
  }
}
$('logout').onclick=logout;
$('auth').onsubmit=e=>{e.preventDefault();key=$('token').value.trim();login()};
async function refresh(){
  if($('refresh').disabled)return;
  $('refresh').disabled=true;
  try{
    const s=await api('status');
    for(const id of ['gateway','adguard']){
      $(id).className=s[id]?'good':'bad';
      $(id).textContent=s[id]?t('Доступен','Online'):t('Ошибка','Failed');
    }
    $('ip').textContent=s.ip;
    $('upstream').textContent=s.upstream;
    $('protocols').textContent=['DNS',s.dot&&'DoT',s.doh&&'DoH'].filter(Boolean).join(' · ');
    $('time').textContent=t('Проверено в ','Checked at ')+new Date().toLocaleTimeString(t('ru-RU','en-US'));
  }catch{
    $('time').textContent=offline;
    for(const id of ['gateway','adguard']){$(id).className='';$(id).textContent='—'}
  }finally{$('refresh').disabled=false}
}
$('refresh').onclick=refresh;
setInterval(()=>{if(state&&!document.hidden)refresh()},30000);
function render(){
  const filter=$('filter').value.trim().toLowerCase();
  const matches=state.rules.map((name,index)=>({name,index,type:name.startsWith('*.')?'wild':'exact'}))
    .filter(r=>(tab==='all'||tab===r.type)&&r.name.toLowerCase().includes(filter));
  $('count').textContent=state.rules.length;
  page=Math.max(0,Math.min(page,Math.ceil(matches.length/pageSize)-1));
  const start=page*pageSize;
  const rows=$('rows');
  rows.replaceChildren();
  for(const {name,index,type} of matches.slice(start,start+pageSize)){
    const row=document.createElement('div');
    row.className='row '+type;
    row.innerHTML='<i>'+icon(type)+'</i><strong></strong><small></small>';
    row.querySelector('strong').textContent=name;
    row.querySelector('small').textContent=type==='wild'?t('Поддомены','Subdomains'):t('Точное','Exact');
    for(const action of ['edit','remove']){
      const button=document.createElement('button');
      button.innerHTML=icon(action);
      button.title=(action==='edit'?t('Изменить','Edit'):t('Удалить','Delete'))+' '+name;
      button.setAttribute('aria-label',button.title);
      button.onclick=()=>openEditor(index,action==='remove');
      row.append(button);
    }
    rows.append(row);
  }
  if(!matches.length){
    const empty=document.createElement('div');
    empty.className='empty';empty.textContent=t('Нет подходящих правил','No matching rules');rows.append(empty);
  }
  $('range').textContent=(matches.length?(start+1)+'–'+Math.min(start+pageSize,matches.length):'0')+t(' из ',' of ')+matches.length;
  $('prev').disabled=!page;
  $('next').disabled=start+pageSize>=matches.length;
}
$('prev').onclick=()=>{page--;render()};
$('next').onclick=()=>{page++;render()};
$('filter').oninput=()=>{page=0;render()};
document.querySelectorAll('[data-tab]').forEach(button=>button.onclick=()=>{
  document.querySelector('.tabs .on').classList.remove('on');
  button.classList.add('on');page=0;tab=button.dataset.tab;render();
});
function openEditor(index,remove){
  editIndex=index;removing=remove;
  $('action').textContent=remove?t('Удалить правило?','Delete rule?'):index<0?t('Добавить домен','Add domain'):t('Изменить правило','Edit rule');
  $('domain').value=state.rules[index]||'';
  $('domain').readOnly=remove;
  $('hint').textContent=remove?t('Правило перестанет действовать для новых запросов.','This rule will stop applying to new requests.'):t('example.com — только этот домен. *.example.com — все его поддомены.','example.com matches only this domain. *.example.com matches its subdomains.');
  $('problem').textContent='';
  $('save').textContent=remove?t('Удалить','Delete'):t('Сохранить','Save');
  $('save').classList.toggle('danger',remove);
  $('modal').showModal();
}
$('add').onclick=()=>openEditor(-1,false);
$('cancel').onclick=$('close').onclick=()=>$('modal').close();
$('editor').onsubmit=async e=>{
  e.preventDefault();
  const rules=state.rules.slice();
  if(removing)rules.splice(editIndex,1);
  else if(editIndex<0)rules.unshift($('domain').value);
  else rules[editIndex]=$('domain').value;
  if(!rules.length){$('problem').textContent=t('Оставьте хотя бы одно правило.','Keep at least one rule.');return}
  $('save').disabled=true;
  try{
    state=await api('rules',{revision:state.revision,rules});
    $('modal').close();
    $('result').textContent='';
    if(!removing){$('filter').value='';document.querySelector('[data-tab="all"]').click();page=Math.floor(Math.max(editIndex,0)/pageSize)}
    render();
    toast(t('Правила применены','Rules applied'));
  }catch(err){
    if(err===409){
      $('modal').close();
      try{state=await api('rules');render();toast(t('Правила изменены в другом окне. Повторите правку.','Rules changed elsewhere. Retry your edit.'))}catch{toast(offline)}
    }else $('problem').textContent=err===400?t('Проверьте формат, дубликаты и лимит в 2048 правил.','Check format, duplicate rules and the 2048 rule limit.'):t('Не удалось сохранить правила.','Could not save rules.');
  }finally{$('save').disabled=false}
};
$('test').onsubmit=async e=>{
  e.preventDefault();
  try{
    const match=await api('match?host='+encodeURIComponent($('hostname').value.trim()));
    $('result').textContent=match.doh?t('Локальный DoH','Local DoH'):match.rule?t('Через шлюз · ','Via gateway · ')+match.rule:t('Напрямую · нет правила','Direct · no matching rule');
  }catch(err){$('result').textContent=err===400?t('Введите доменное имя без URL','Enter a hostname without a URL'):offline}
};
if(key)login();
