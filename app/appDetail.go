package main

import (
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"sync"
)

type DetailData struct {
	Info           cacheItem
	Global         GlobalData
	Afflictions    []Affliction
	InventoryItems []InventoryRow
	Catalog        []CatalogCell
	Categories     []CategoryTab
	DayLabel       string
	BackupDateFmt  string
	BackupTimeFmt  string
	CondClass      string
	CondWidth      string
	ID             string
}

var detailTmpl = newPageTemplate("detail", `<!DOCTYPE html>
<html lang="{{Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Info.Region}} — LongDark Backup</title>
<link rel="stylesheet" href="/web/style.css">
<link rel="icon" href="/web/favicon.png">
</head>
<body>
<div class="container">
  <div class="detail-page">
    <div class="detail-top">
      <a href="#" class="back-link" onclick="history.back();return false">&#8592; {{T "back"}}</a>
      {{template "lang_switch" .}}
    </div>

    <div class="detail-content">
      <img class="detail-img" src="/img/{{.ID}}" alt="Screenshot">
      <div class="detail-info">
        <div class="detail-title">{{.Info.Region}}</div>
        <div class="detail-mode">{{.Info.XPMode}} &middot; {{.Info.GameMode}}</div>

        <div class="detail-stats">
          <div class="detail-stat">
            <span class="detail-stat-label">{{T "survival"}}</span>
            <span class="detail-stat-value">{{.Info.HoursSurvived}}</span>
          </div>
          <div class="detail-stat">
            <span class="detail-stat-label">{{T "condition"}}</span>
            <span class="detail-stat-value">
              {{.Info.Condition}}%
              <span class="condition-bar {{.CondClass}}"><span class="condition-fill" style="width:{{.CondWidth}}"></span></span>
            </span>
          </div>
          {{if .Global.Hunger}}<div class="detail-stat">
            <span class="detail-stat-label">{{T "hunger"}}</span>
            <span class="detail-stat-value">{{.Global.Hunger}}</span>
          </div>{{end}}
          {{if .Global.Thirst}}<div class="detail-stat">
            <span class="detail-stat-label">{{T "thirst"}}</span>
            <span class="detail-stat-value">{{.Global.Thirst}}</span>
          </div>{{end}}
          {{if .Global.Fatigue}}<div class="detail-stat">
            <span class="detail-stat-label">{{T "fatigue"}}</span>
            <span class="detail-stat-value">{{.Global.Fatigue}}</span>
          </div>{{end}}
          {{if .Global.Freezing}}<div class="detail-stat">
            <span class="detail-stat-label">{{T "freezing"}}</span>
            <span class="detail-stat-value">{{.Global.Freezing}}</span>
          </div>{{end}}
          <div class="detail-stat">
            <span class="detail-stat-label">{{T "world_explored"}}</span>
            <span class="detail-stat-value">{{.Info.WorldExplored}}%</span>
          </div>
          <div class="detail-stat">
            <span class="detail-stat-label">{{T "character"}}</span>
            <span class="detail-stat-value">{{.Info.Persona}}</span>
          </div>
        </div>
        {{if .Global.AfflictionDetails}}
        <div class="detail-afflictions">
          {{range .Global.AfflictionDetails}}
          <span class="affliction-tag">
            {{.Name}}{{if .TimeLeft}}<span class="affliction-time">{{T "aff_time_left"}} {{.TimeLeft}}</span>{{else if .Elapsed}}<span class="affliction-time">{{T "aff_elapsed"}} {{.Elapsed}}</span>{{end}}{{if .RestNeed}}<span class="affliction-time">{{T "aff_rest_left"}} {{.RestLeft}} / {{.RestNeed}}</span>{{else if .RestLeft}}<span class="affliction-time">{{T "aff_rest_left"}} {{.RestLeft}}</span>{{end}}
          </span>
          {{end}}
        </div>
        {{end}}

        <div class="detail-meta">
          {{T "backup_label"}}: {{.BackupDateFmt}}, {{.BackupTimeFmt}}<br>
          {{T "save_label"}}: {{.Info.DisplayName}} &middot; {{.Info.Timestamp}}
        </div>

        <div class="detail-actions">
          <button class="btn-edit" onclick="showEditModal()">&#9998; {{T "edit"}}</button>
          <button class="btn-restore" onclick="showModal()">&#8635; {{T "restore"}}</button>
        </div>
      </div>
    </div>
  </div>
</div>

<div id="modal" class="modal-overlay hidden">
  <div class="modal-box">
    <h2>{{T "restore_confirm"}}</h2>
    <p>{{.Info.Region}} &middot; {{.Info.HoursSurvived}}</p>
    <p>{{T "backup_from"}} {{.BackupTimeFmt}}</p>
    <p class="modal-warning">{{T "overwrite_warn"}}</p>
    <div class="modal-buttons">
      <button class="btn-cancel" onclick="hideModal()">{{T "cancel"}}</button>
      <button class="btn-restore" onclick="doRestore()">{{T "restore"}}</button>
    </div>
  </div>
</div>

<script type="application/json" id="edit-initial">{"condition":{{num2 .Global.Condition}},"calories":{{num0 .Global.CaloriesValue}},"thirst":{{num2 .Global.ThirstValue}},"fatigue":{{num2 .Global.FatigueValue}},"freezing":{{num2 .Global.FreezingValue}},"time":true,"day":{{.Global.DayNumber}},"hour":{{num2 .Global.HourOfDay}}{{range .Afflictions}},"aff_{{.Key}}":{{.Active}}{{end}}}</script>

<div id="edit-modal" class="modal-overlay hidden">
  <div class="modal-box modal-box-wide">
    <h2>{{T "edit_title"}}</h2>
    <p>{{.Info.Region}} &middot; {{.Info.HoursSurvived}}</p>

    <div class="edit-tabs">
      <button type="button" class="edit-tab active" data-tab="params" onclick="showTab('params')">{{T "tab_params"}}</button>
      <button type="button" class="edit-tab" data-tab="time" onclick="showTab('time')">{{T "tab_time"}}</button>
      <button type="button" class="edit-tab" data-tab="inventory" onclick="showTab('inventory')">{{T "tab_inventory"}} <span class="tab-count">{{len .InventoryItems}}</span></button>
    </div>

    <div class="edit-pane" id="pane-params">
      <div class="edit-section">{{T "needs_section"}}</div>
      <div class="edit-grid">
        {{template "edit-number" dict "Field" "condition" "Ranged" true "Label" (T "condition_input") "Unit" "%" "Hint" (T "hint_condition") "Value" (num2 .Global.Condition) "Min" (limMin "condition") "Max" .Global.ConditionMax "Step" (limStep "condition")}}
        {{template "edit-number" dict "Field" "calories" "Ranged" true "Label" (T "calories_input") "Unit" "kcal" "Hint" (T "hint_calories") "Value" (num0 .Global.CaloriesValue) "Min" (limMin "calories") "Max" .Global.CalorieMax "Step" (limStep "calories")}}
        {{template "edit-number" dict "Field" "thirst" "Ranged" true "Label" (T "thirst_input") "Unit" "%" "Hint" (T "hint_thirst") "Value" (num2 .Global.ThirstValue) "Min" (limMin "thirst") "Max" (limMax "thirst") "Step" (limStep "thirst")}}
        {{template "edit-number" dict "Field" "fatigue" "Ranged" true "Label" (T "fatigue_input") "Unit" "%" "Hint" (T "hint_fatigue") "Value" (num2 .Global.FatigueValue) "Min" (limMin "fatigue") "Max" (limMax "fatigue") "Step" (limStep "fatigue")}}
        {{template "edit-number" dict "Field" "freezing" "Ranged" true "Label" (T "freezing_input") "Unit" "%" "Hint" (T "hint_freezing") "Value" (num2 .Global.FreezingValue) "Min" (limMin "freezing") "Max" (limMax "freezing") "Step" (limStep "freezing")}}
      </div>

      <div class="edit-section">{{T "afflictions_section"}}</div>
      <div class="edit-grid edit-afflictions">
        {{range .Afflictions}}
        <label class="modal-check">
          <input type="checkbox" data-affliction="{{.Key}}"{{if .Active}} checked{{end}}>
          <span>{{.Label}}</span>
        </label>
        {{end}}
      </div>
    </div>

    <div class="edit-pane hidden" id="pane-time">
      <div class="edit-section">{{T "time_section"}} <span class="edit-count">{{.DayLabel}}</span></div>
      <div class="edit-grid">
        {{template "edit-number" dict "Field" "day" "Label" (T "day_input") "Unit" "" "Hint" (T "hint_day") "Value" .Global.DayNumber "Max" 0 "Step" 1 "Ranged" false}}
        {{template "edit-number" dict "Field" "hour" "Label" (T "hour_input") "Unit" (T "unit_hour") "Hint" (T "hint_hour") "Value" .Global.HourOfDay "Max" 24 "Step" 0.01 "Ranged" true}}
      </div>
      <p class="modal-note">{{T "time_warn"}}</p>
    </div>

    <div class="edit-pane hidden" id="pane-inventory">
      <div class="edit-section">{{T "inv_title"}} <span class="edit-count">{{len .InventoryItems}} {{T "items_count"}}</span></div>
      {{if .InventoryItems}}
      <div class="inv-active" id="inv-active">
        {{range .InventoryItems}}
        <label class="inv-cell" title="{{.Label}}{{if .Amount}} {{.Amount}}{{end}}{{if .Volume}} · {{.Volume}}{{end}}" data-search="{{lower .Label}} {{lower .Prefab}}" data-cat="{{.Category}}">
          <input type="checkbox" data-inv-index="{{.Index}}">
          <img src="{{.IconURL}}" alt="" loading="lazy">
          {{if .Volume}}<span class="inv-vol{{if .BadVolume}} inv-vol-bad{{end}}"{{if .HasVolume}} data-vol-index="{{.Index}}" title="{{T "fix_volume"}}"{{end}}>{{.Volume}}</span>{{end}}
          {{if .Amount}}<span class="inv-badge">{{.Amount}}</span>{{end}}
          {{if and (ge .Condition 0.0) (lt .Condition 101.0) (gt .Condition 0.0)}}<span class="inv-fresh" style="--v:{{num0 .Condition}}">{{num0 .Condition}}%</span>{{end}}
          {{if .Hot}}<span class="inv-hot" title="{{T "hot"}}">{{T "hot"}}</span>{{end}}
          {{if .Cooled}}<span class="inv-cooled" title="{{T "cooled"}}">{{T "cooled"}}</span>{{end}}
          <span class="inv-cap">{{.Label}}</span>
        </label>
        {{end}}
      </div>
      <div class="inv-tools">
        <button type="button" class="btn-cancel btn-small" onclick="invSelectAll(true)">{{T "select_all"}}</button>
        <button type="button" class="btn-cancel btn-small" onclick="invSelectAll(false)">{{T "select_none"}}</button>
        <button type="button" class="btn-danger btn-small" onclick="invRemove()">&#128465; {{T "remove_selected"}} <span id="inv-selected">0</span></button>
      </div>
      {{else}}
      <p class="modal-note">{{T "inventory_empty"}}</p>
      {{end}}

      <div class="edit-section">{{T "add_item_section"}}</div>
      <div class="inv-toolbar">
        <input type="text" class="modal-input inv-search" id="inv-search" placeholder="{{T "search_item"}}" oninput="invFilter()">
        <span class="inv-total" id="inv-total"></span>
      </div>
      <div class="inv-cats" id="inv-cats">
        <button type="button" class="inv-cat active" data-cat="" onclick="invCat(this)">{{T "all_items"}}</button>
        {{range .Categories}}
        <button type="button" class="inv-cat" data-cat="{{.Key}}" onclick="invCat(this)">{{.Label}} <span class="tab-count">{{.Count}}</span></button>
        {{end}}
      </div>

      <div class="inv-grid" id="inv-catalog">
        {{range .Catalog}}
        <label class="inv-cell inv-pick" title="{{.Label}}" data-search="{{lower .Label}} {{lower .Prefab}}" data-cat="{{.Category}}" data-prefab="{{.Prefab}}" data-unit="{{.Units}}" data-label="{{.Label}}" onclick="invPick(this, event)">
          <img src="{{.IconURL}}" alt="" loading="lazy">
          <span class="inv-cap">{{.Label}}</span>
        </label>
        {{end}}
      </div>

      <div class="inv-addbar" id="inv-addbar">
        <span class="inv-add-target" id="inv-add-target">{{T "pick_item_hint"}}</span>
        <label class="inv-units-label">{{T "quantity"}}
          <input type="number" class="modal-input inv-units" id="inv-units" min="1" max="100000" step="1" value="1" disabled>
          <span class="inv-units-hint" id="inv-units-hint"></span>
        </label>
        <button type="button" class="btn-edit btn-small" id="inv-add-btn" onclick="invAdd()" disabled>{{T "add_to_queue"}}</button>
      </div>
      <div class="inv-queue" id="inv-queue"></div>
    </div>

    <p class="modal-note">{{T "edit_warn"}}</p>

    <div class="modal-buttons">
      <button class="btn-cancel" onclick="hideEditModal()">{{T "cancel"}}</button>
      <button class="btn-edit" onclick="doEdit()">{{T "save"}}</button>
    </div>
  </div>
</div>

<script>
function showModal(){document.getElementById('modal').classList.remove('hidden')}
function hideModal(){document.getElementById('modal').classList.add('hidden')}
function showEditModal(){document.getElementById('edit-modal').classList.remove('hidden')}
function hideEditModal(){document.getElementById('edit-modal').classList.add('hidden')}
function doRestore(){
  fetch('/restore/{{.ID}}',{method:'POST'})
  .then(function(r){return r.json()})
  .then(function(d){
    if(d.ok){window.location='/'}
    else{alert(d.error);hideModal()}
  })
  .catch(function(e){alert(e);hideModal()})
}
function syncRange(num){
  var range=num.parentNode.querySelector('input[type=range]');
  if(range){range.value=num.value}
}
function syncNumber(range){
  var num=range.parentNode.querySelector('input[type=number]');
  if(num){num.value=range.value}
}
function showTab(name){
  var tabs=document.querySelectorAll('.edit-tab');
  for(var i=0;i<tabs.length;i++){tabs[i].classList.toggle('active', tabs[i].getAttribute('data-tab')===name)}
  var panes=['params','time','inventory'];
  for(var j=0;j<panes.length;j++){
    var el=document.getElementById('pane-'+panes[j]);
    if(el){el.classList.toggle('hidden', panes[j]!==name)}
  }
}
var invCatSel='';
function invCat(btn){
  invCatSel=btn.getAttribute('data-cat')||'';
  var all=document.querySelectorAll('.inv-cat');
  for(var i=0;i<all.length;i++){all[i].classList.toggle('active', all[i]===btn)}
  invFilter();
}
function invFilter(){
  var q=(document.getElementById('inv-search').value||'').toLowerCase();
  var cells=document.querySelectorAll('#inv-active .inv-cell, #inv-catalog .inv-cell');
  for(var i=0;i<cells.length;i++){
    var c=cells[i];
    var hay=c.getAttribute('data-search')||'';
    var cat=c.getAttribute('data-cat')||'';
    var ok=(q===''||hay.indexOf(q)>=0)&&(invCatSel===''||cat===invCatSel);
    c.style.display=ok?'':'none';
  }
}
function invSelectAll(on){
  var boxes=document.querySelectorAll('#inv-active [data-inv-index]');
  for(var i=0;i<boxes.length;i++){boxes[i].checked=on}
  invUpdateSelected();
}
function invUpdateSelected(){
  var n=document.querySelectorAll('#inv-active [data-inv-index]:checked').length;
  var el=document.getElementById('inv-selected');
  if(el){el.textContent='('+n+')'}
}
function invRemove(){
  var boxes=document.querySelectorAll('#inv-active [data-inv-index]:checked');
  var n=boxes.length;
  if(n===0){return}
  if(!confirm('{{T "remove_confirm"}} ('+n+')')){return}
  for(var i=0;i<boxes.length;i++){
    boxes[i].disabled=true;
    boxes[i].parentNode.classList.add('inv-removed');
  }
  invUpdateSelected();
}
document.addEventListener('change',function(e){
  if(e.target && e.target.matches && e.target.matches('#inv-active [data-inv-index]')){invUpdateSelected()}
});

// ── Repair a corrupted container volume ──
var invVolFixes={};
document.addEventListener('click',function(e){
  var el=e.target;
  if(!el || !el.matches || !el.matches('#inv-active .inv-vol')){return}
  var idx=el.getAttribute('data-vol-index');
  if(idx===null){return}
  e.preventDefault();
  e.stopPropagation();
  var v=prompt('{{T "fix_volume_prompt"}}', '1');
  if(v===null){return}
  var n=parseFloat(String(v).replace(',','.'));
  if(isNaN(n)||n<0||n>100){alert('{{T "range_error"}}'.replace('%v','0').replace('%v','100'));return}
  invVolFixes[idx]=n;
  el.classList.remove('inv-vol-bad');
  el.textContent=n.toFixed(2)+' {{T "liters"}}';
  el.classList.add('inv-vol-fixed');
});

// ── Add queue: one item type at a time, with an amount ──
var invQueue=[];
var invPicked=null;

var UNIT_LABELS={pieces:'{{T "unit_pieces"}}',liters:'{{T "unit_liters"}}',calories:'{{T "unit_calories"}}',kg:'{{T "unit_kg"}}'};

function invPick(el, ev){
  // Selecting a new item replaces the earlier pick and its amount.
  var prev=document.querySelector('.inv-pick.picked');
  if(prev && prev!==el){prev.classList.remove('picked')}
  if(el.classList.contains('picked')){
    el.classList.remove('picked');
    invPicked=null;
    invSyncAddBar();
    if(ev){ev.preventDefault()}
    return;
  }
  el.classList.add('picked');
  invPicked={
    prefab: el.getAttribute('data-prefab'),
    label: el.getAttribute('data-label'),
    unit: el.getAttribute('data-unit')||'pieces'
  };
  invSyncAddBar();
  if(ev){ev.preventDefault()}
}

function invSyncAddBar(){
  var input=document.getElementById('inv-units');
  var btn=document.getElementById('inv-add-btn');
  var target=document.getElementById('inv-add-target');
  var hint=document.getElementById('inv-units-hint');
  if(!input||!btn){return}
  if(!invPicked){
    target.textContent='{{T "pick_item_hint"}}';
    hint.textContent='';
    input.disabled=true;
    btn.disabled=true;
    return;
  }
  target.textContent=invPicked.label;
  input.disabled=false;
  btn.disabled=false;
  if(invPicked.unit==='liters' || invPicked.unit==='kg'){
    hint.textContent=UNIT_LABELS[invPicked.unit]||'';
    input.step='any'; input.min='0.05'; input.value='1';
  } else if(invPicked.unit==='calories' || invPicked.unit==='none'){
    // Items stored one per slot: the number is how many copies to add.
    hint.textContent='{{T "copies"}}';
    input.step='1'; input.min='1'; input.value='1';
  } else {
    hint.textContent=UNIT_LABELS[invPicked.unit]||'';
    input.step='1'; input.min='1'; input.value='1';
  }
}

function invAdd(){
  if(!invPicked){return}
  var units=0, copies=1;
  var raw=parseFloat(document.getElementById('inv-units').value);
  if(invPicked.unit==='liters'||invPicked.unit==='kg'){
    units=(isNaN(raw)||raw<=0)?1:raw;
  } else if(invPicked.unit==='pieces'){
    units=(isNaN(raw)||raw<1)?1:Math.round(raw);
  } else {
    copies=(isNaN(raw)||raw<1)?1:Math.round(raw);
  }
  invQueue.push({prefab:invPicked.prefab, label:invPicked.label, units:units, unit:invPicked.unit, copies:copies});
  var el=document.querySelector('.inv-pick.picked');
  if(el){el.classList.remove('picked')}
  invPicked=null;
  invSyncAddBar();
  invRenderQueue();
}

function invRenderQueue(){
  var box=document.getElementById('inv-queue');
  if(!box){return}
  box.innerHTML='';
  for(var i=0;i<invQueue.length;i++){
    var q=invQueue[i];
    var row=document.createElement('span');
    row.className='inv-queue-item';
    var amount='';
    if(q.unit==='liters'||q.unit==='kg'){amount=q.units+' '+UNIT_LABELS[q.unit]}
    else if(q.unit==='pieces'&&q.units>1){amount='\u00d7'+q.units}
    else if(q.copies>1){amount='\u00d7'+q.copies}
    row.textContent=q.label+(amount?' '+amount:'');
    var x=document.createElement('button');
    x.type='button'; x.className='inv-queue-del'; x.textContent='\u00d7';
    x.setAttribute('data-i', i);
    x.onclick=(function(idx){return function(){invQueue.splice(idx,1);invRenderQueue()}})(i);
    row.appendChild(x);
    box.appendChild(row);
  }
}

function doEdit(){
  var initial=JSON.parse(document.getElementById('edit-initial').textContent);
  var body={};
  var inputs=document.querySelectorAll('#edit-modal [data-field]');
  for(var i=0;i<inputs.length;i++){
    var el=inputs[i],f=el.getAttribute('data-field');
    if(el.value===''){continue}
    var v=parseFloat(el.value);
    if(isNaN(v)){continue}
    if(v!==initial[f]){body[f]=v}
  }
  var aff={},changed=false;
  var boxes=document.querySelectorAll('#edit-modal [data-affliction]');
  for(var j=0;j<boxes.length;j++){
    var b=boxes[j],k=b.getAttribute('data-affliction');
    if(b.checked!==initial['aff_'+k]){aff[k]=b.checked;changed=true}
  }
  if(changed){body.afflictions=aff}

  var removed=[];
  var invBoxes=document.querySelectorAll('#inv-active [data-inv-index]');
  for(var m=0;m<invBoxes.length;m++){
    if(invBoxes[m].checked && invBoxes[m].disabled){removed.push(parseInt(invBoxes[m].getAttribute('data-inv-index'),10))}
  }
  if(removed.length>0){body.remove_items=removed}

  if(invQueue.length>0){
    var items=[], amounts=[];
    for(var a=0;a<invQueue.length;a++){
      var q=invQueue[a], copies=q.copies||1;
      for(var c=0;c<copies;c++){
        items.push(q.prefab);
        amounts.push(q.units);
      }
    }
    body.add_items=items;
    body.add_amounts=amounts;
  }

  if(Object.keys(invVolFixes).length>0){body.set_volume=invVolFixes}
  if(initial.time){
    var dayEl=document.querySelector('#pane-time [data-field=day]');
    var hourEl=document.querySelector('#pane-time [data-field=hour]');
    if(dayEl&&dayEl.value!==''){
      var dv=parseInt(dayEl.value,10);
      if(!isNaN(dv)&&dv!==initial.day){body.day=dv}
    }
    if(hourEl&&hourEl.value!==''){
      var hv=parseFloat(hourEl.value);
      if(!isNaN(hv)&&hv!==initial.hour){body.hour=hv}
    }
  }

  if(Object.keys(body).length===0){alert('{{T "edit_empty"}}');return}
  fetch('/edit/{{.ID}}',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})
  .then(function(r){return r.json()})
  .then(function(d){
    if(d.ok){window.location.reload()}
    else{alert(d.error)}
  })
  .catch(function(e){alert(e)})
}
document.addEventListener('keydown',function(e){if(e.key==='Escape'){hideModal();hideEditModal()}})
</script>
</body>
</html>`)

func ImgHandler(w http.ResponseWriter, r *http.Request) {
	id := filepath.Base(r.URL.Path)

	_, img, err := loadData(id)
	if err != nil || len(img) == 0 {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Write(img)
}

func SaveDetailHandler(w http.ResponseWriter, r *http.Request) {
	id := filepath.Base(r.URL.Path)

	info, err := loadInfoForce(id)
	if err != nil {
		http.Error(w, "Save not found", http.StatusNotFound)
		return
	}

	bDate := backupDate(id)
	bTime := ""
	if len(id) >= 19 {
		bTime = id[11:13] + ":" + id[14:16] + ":" + id[17:19]
	}

	gd := loadGlobalData(id)

	data := DetailData{
		Info:           info,
		Global:         gd,
		Afflictions:    afflictionList(gd),
		InventoryItems: inventoryRows(gd),
		Catalog:        catalogCells(),
		Categories:     categoryTabs(),
		DayLabel:       fmt.Sprintf(T(MsgDayLabel), gd.DayNumber),
		BackupDateFmt:  formatDate(bDate),
		BackupTimeFmt:  bTime,
		CondClass:      condClass(info.Condition),
		CondWidth:      condWidth(info.Condition),
		ID:             id,
	}

	renderHTML(w, detailTmpl, data)
}

// InventoryRow is one inventory cell in the save editor table.
type InventoryRow struct {
	Index     int
	Prefab    string
	Label     string
	Amount    string  // formatted amount, e.g. "×5", "320 kcal"
	Volume    string  // formatted volume for containers, e.g. "2.31 л", "0 л"
	BadVolume bool    // stored volume is implausible (game bug or corruption)
	HasVolume bool    // the item is a container with a stored volume
	Condition float64 // m_CurrentHPProxy, 0 when the game stores none
	Hot       bool    // heated food/drink still warm
	Cooled    bool    // heated food/drink that has cooled down
	IconURL   template.URL
	Category  string
}

// foodHotHours is how long heated food/drink stays hot, in game hours.
const foodHotHours = 1.0

// foodHeatState reports whether a heated item is still hot or has cooled.
func foodHeatState(times int, heatHours, now float64) (hot, cooled bool) {
	if times <= 0 {
		return false, false
	}
	if now-heatHours <= foodHotHours {
		return true, false
	}
	return false, true
}

// inventoryRows flattens the parsed inventory for rendering.
func inventoryRows(gd GlobalData) []InventoryRow {
	if gd.Inventory == nil {
		return nil
	}
	items := gd.Inventory.Items()
	out := make([]InventoryRow, 0, len(items))
	for i, it := range items {
		cat := itemCategoryOf(it.Prefab)
		icon := ""
		if d, ok := catalogByPrefab[it.Prefab]; ok {
			icon = d.Icon
		}
		hot, cooled := foodHeatState(it.HeatedTimes, it.HeatHours, gd.HoursPlayed)
		out = append(out, InventoryRow{
			Index:     i,
			Prefab:    it.Prefab,
			Label:     itemLabel(it.Prefab),
			Amount:    formatAmount(it.Units, it.Unit),
			Volume:    formatVolume(it),
			BadVolume: it.VolumeUnit == unitsLiters && !it.VolumeOK,
			HasVolume: it.VolumeUnit == unitsLiters,
			Condition: it.Condition,
			Hot:       hot,
			Cooled:    cooled,
			IconURL:   template.URL(iconDataURL(itemIcon(it.Prefab, cat, icon))),
			Category:  cat,
		})
	}
	return out
}

// formatAmount renders an item amount for its unit kind.
func formatAmount(v float64, kind unitKind) string {
	switch kind {
	case unitsLiters:
		if v <= 0 {
			return ""
		}
		if v >= 1 {
			return fmt.Sprintf("%.2f %s", v, T(MsgLiters))
		}
		return fmt.Sprintf("%.0f %s", v*1000, T(MsgMl))
	case unitsCalories:
		return fmt.Sprintf("%.0f %s", v, T(MsgUnitCalories))
	case unitsPercent:
		return fmt.Sprintf("%.0f%%", v)
	default:
		// Stacks always show their count, including a single round: ammo and
		// casings are meaningless without the number.
		if v >= 1 {
			return fmt.Sprintf("\u00d7%.0f", v)
		}
		return ""
	}
}

// formatVolume renders a container's volume, always showing something for
// containers so an empty or corrupted one is obvious.
func formatVolume(it InvItem) string {
	if it.VolumeUnit != unitsLiters {
		return ""
	}
	if !it.VolumeOK {
		// Implausible value stored by the game (uninitialized memory).
		return fmt.Sprintf("\u26a0 %.3g %s", it.Volume, T(MsgLiters))
	}
	if it.Volume <= 0 {
		return "0 " + T(MsgLiters)
	}
	if it.Volume >= 1 {
		return fmt.Sprintf("%.2f %s", it.Volume, T(MsgLiters))
	}
	return fmt.Sprintf("%.0f %s", it.Volume*1000, T(MsgMl))
}

// CatalogCell is one tile of the "add item" grid.
type CatalogCell struct {
	Prefab   string
	Label    string
	Category string
	Units    string // pieces, liters or calories
	IconURL  template.URL
}

var (
	catalogCellsOnce  sync.Once
	catalogCellsCache []CatalogCell
)

// catalogCells prepares the add-item grid with icons. The catalog is static,
// so it is built once and reused across requests.
func catalogCells() []CatalogCell {
	catalogCellsOnce.Do(func() {
		out := make([]CatalogCell, 0, len(inventoryCatalog))
		for _, d := range inventoryCatalog {
			out = append(out, CatalogCell{
				Prefab:   d.Prefab,
				Label:    d.Label(),
				Category: d.Category,
				Units:    catalogUnits(d),
				IconURL:  template.URL(iconDataURL(itemIcon(d.Prefab, d.Category, d.Icon))),
			})
		}
		catalogCellsCache = out
	})
	return catalogCellsCache
}

// catalogUnits names the measurement a catalog entry uses. Only kinds whose
// amount the backend actually stores get a countable unit; "none" hides the
// quantity input so the queue and the saved inventory cannot disagree.
func catalogUnits(d itemDef) string {
	switch d.Kind {
	case kindWater, kindLiquid, kindKerosene:
		return "liters"
	case kindFood:
		// Food is added in pieces; the piece's own calories come with it.
		return "pieces"
	case kindStack:
		return "pieces"
	}
	return "none"
}

// CategoryTab is one category filter button.
type CategoryTab struct {
	Key   string
	Label string
	Count int
}

// categoryCounts counts catalog entries per category once, at init.
var categoryCounts = func() map[string]int {
	counts := map[string]int{}
	for _, d := range inventoryCatalog {
		counts[d.Category]++
	}
	return counts
}()

// categoryTabs lists non-empty catalog categories in display order.
func categoryTabs() []CategoryTab {
	counts := categoryCounts
	out := make([]CategoryTab, 0, len(categoryOrder))
	for _, c := range categoryOrder {
		if counts[c] == 0 {
			continue
		}
		out = append(out, CategoryTab{Key: c, Label: T(categoryMsgKey(c)), Count: counts[c]})
	}
	return out
}

// categoryMsgKey maps a category id to its i18n message key.
func categoryMsgKey(cat string) string {
	switch cat {
	case "food":
		return MsgCatFood
	case "fire":
		return MsgCatFire
	case "weapons":
		return MsgCatWeapons
	case "tools":
		return MsgCatTools
	case "medicine":
		return MsgCatMedicine
	case "materials":
		return MsgCatMaterials
	case "clothing":
		return MsgCatClothing
	case "keys":
		return MsgCatKeys
	case "notes":
		return MsgCatNotes
	}
	return MsgCatMisc
}

// itemLabel returns the Russian display name, falling back to a readable
// form of the prefab name.
func itemLabel(prefab string) string {
	if name, ok := itemNamesRU[prefab]; ok {
		return name
	}
	return shortGearName(prefab)
}

// afflictionList builds the editor's affliction list with localized labels
// and current active states.
func afflictionList(gd GlobalData) []Affliction {
	out := make([]Affliction, 0, len(afflictionDefs))
	for _, d := range afflictionDefs {
		out = append(out, Affliction{
			Key:    d.Key,
			Label:  T(d.Msg),
			Active: gd.ActiveAffliction[d.Key],
		})
	}
	return out
}
