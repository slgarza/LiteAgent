'use strict';

const maxProcedureSteps = 12;
const procedureKinds = {procedure: 'Procedure', task: 'AI task', skill: 'Saved skill', reminder: 'Reminder'};
let scheduleSignature = '', procedureCatalogSignature = '', editingScheduleID = '', pendingSchedule = null, procedureStepID = 0;

function procedureOptions(select, items, emptyLabel, selected = select.value) {
  const options = [];
  if (emptyLabel) options.push(new Option(emptyLabel, ''));
  for (const item of items) {
    const option = new Option(item.name + (item.disabled ? ' (disabled)' : ''), item.id);
    option.disabled = !!item.disabled;
    options.push(option);
  }
  if (selected && !items.some(item => item.id === selected)) {
    const option = new Option('Unavailable selection', selected);
    option.disabled = true;
    options.push(option);
  }
  select.replaceChildren(...options);
  if (selected) select.value = selected;
}

function stepField(row, field) { return row.querySelector('[data-step-field="' + field + '"]'); }
function stepButton(row, action) { return row.querySelector('[data-step-action="' + action + '"]'); }
function procedureRows() { return [...$('procedure-steps').children]; }

function procedureRoute(target) {
  let connection = null, model = state.config.model;
  for (const row of procedureRows()) {
    const id = stepField(row, 'connection_id').value;
    if (id) {
      connection = state.connections.find(item => item.id === id);
      model = connection?.model || '';
    }
    if (row === target) return {connection, model};
    model = stepField(row, 'model').value.trim() || model;
  }
  return {connection, model};
}

function refreshProcedureSteps(resetModels = false) {
  const rows = procedureRows();
  rows.forEach((row, index) => {
    const label = 'Step ' + (index + 1);
    row.querySelector('[data-step-title]').textContent = label;
    stepButton(row, 'up').setAttribute('aria-label', 'Move ' + label + ' up');
    stepButton(row, 'down').setAttribute('aria-label', 'Move ' + label + ' down');
    stepButton(row, 'remove').setAttribute('aria-label', 'Remove ' + label);
    stepButton(row, 'up').disabled = index === 0;
    stepButton(row, 'down').disabled = index === rows.length - 1;
    stepButton(row, 'remove').disabled = rows.length === 1;
    stepField(row, 'model').placeholder = procedureRoute(row).model || 'Keep the current model';
    if (resetModels) {
      row.querySelector('datalist').replaceChildren();
      row.querySelector('[role=status]').textContent = '';
    }
  });
  $('add-procedure-step').disabled = rows.length >= maxProcedureSteps;
}

async function findProcedureModels(row) {
  const {connection} = procedureRoute(row);
  const message = row.querySelector('[role=status]');
  if (connection === undefined) {
    message.textContent = 'Choose an available connection to find its models.';
    return;
  }
  const source = providerSource(connection || state.config);
  const stillCurrent = () => {
    if (!row.isConnected) return false;
    const current = procedureRoute(row).connection;
    return current !== undefined && current?.id === connection?.id && providerSource(current || state.config) === source;
  };
  await busy(stepButton(row, 'models'), 'Loading…', async () => {
    try {
      const response = connection
        ? await api('connections/models', 'POST', {id: connection.id, provider: connection.provider, base_url: connection.base_url})
        : await api('models');
      if (!stillCurrent()) return;
      const models = [...new Set(response.models || [])].filter(model => typeof model === 'string' && model.trim() && model.length <= 200);
      row.querySelector('datalist').replaceChildren(...models.map(model => new Option(model, model)));
      message.textContent = models.length ? 'Models loaded. Choose one or enter a model ID.' : 'Enter the model ID manually.';
      if (models.length) stepField(row, 'model').focus();
    } catch {
      if (stillCurrent()) message.textContent = 'Could not load models. Enter the model ID manually.';
    }
  });
}

function addProcedureStep(step = {}) {
  const row = $('procedure-step-template').content.firstElementChild.cloneNode(true);
  const {skill_id = '', connection_id = '', model = '', task = ''} = step;
  procedureOptions(stepField(row, 'skill_id'), state.skills, 'Instructions only', skill_id);
  procedureOptions(stepField(row, 'connection_id'), state.connections, 'Keep the current connection', connection_id);
  stepField(row, 'model').value = model;
  stepField(row, 'task').value = task;
  const choices = row.querySelector('datalist');
  choices.id = 'procedure-models-' + (++procedureStepID);
  stepField(row, 'model').setAttribute('list', choices.id);
  stepField(row, 'connection_id').addEventListener('change', () => refreshProcedureSteps(true));
  stepField(row, 'model').addEventListener('input', () => refreshProcedureSteps());
  for (const action of ['up', 'down', 'remove']) {
    stepButton(row, action).addEventListener('click', () => {
      const next = row.nextElementSibling, previous = row.previousElementSibling;
      if (action === 'remove') row.remove();
      if (action === 'up' && previous) previous.before(row);
      if (action === 'down' && next) next.after(row);
      refreshProcedureSteps(true);
      stepField(row.isConnected ? row : next || previous, 'skill_id').focus();
    });
  }
  stepButton(row, 'models').addEventListener('click', () => findProcedureModels(row));
  $('procedure-steps').append(row);
  return row;
}

function scheduleFields() {
  const kind = $('schedule-kind').value;
  const trigger = $('schedule-repeat');
  trigger.options[0].disabled = kind !== 'procedure';
  if (trigger.value === 'manual' && kind !== 'procedure') trigger.value = 'cron';
  const repeat = trigger.value;
  const timed = repeat === 'daily' || repeat === 'once';
  $('cron-field').hidden = repeat !== 'cron'; $('schedule-cron').required = repeat === 'cron';
  $('time-field').hidden = !timed; $('schedule-time').required = timed;
  $('date-field').hidden = repeat !== 'once'; $('schedule-date').required = repeat === 'once';
  $('timezone-field').hidden = repeat === 'manual'; $('schedule-timezone').required = repeat !== 'manual';
  $('schedule-time-help').hidden = repeat === 'manual';
  $('skill-field').hidden = kind !== 'skill'; $('schedule-skill').required = kind === 'skill';
  $('task-field').hidden = kind !== 'task' && kind !== 'skill'; $('schedule-task').required = kind === 'task';
  $('procedure-fields').hidden = kind !== 'procedure';
  if (kind === 'procedure' && !procedureRows().length) addProcedureStep();
  refreshProcedureSteps();
}

function prepareSchedules() {
  if (!state) return;
  if (!$('schedule-timezone').value) $('schedule-timezone').value = state.config.timezone;
  scheduleFields();
  renderSchedules();
}

function resetScheduleEditor(schedule = {}) {
  $('schedule-form').reset();
  editingScheduleID = schedule.id || '';
  pendingSchedule = null;
  $('schedule-editor-title').textContent = editingScheduleID ? 'Edit ' + schedule.title : 'Create procedure';
  $('save-schedule').textContent = editingScheduleID ? 'Save changes' : 'Create procedure';
  $('schedule-title').value = schedule.title || '';
  $('schedule-kind').value = schedule.kind || 'procedure';
  $('schedule-repeat').value = schedule.repeat || 'manual';
  $('schedule-cron').value = schedule.cron || $('schedule-cron').defaultValue;
  $('schedule-time').value = schedule.time || $('schedule-time').defaultValue;
  $('schedule-date').value = schedule.date || '';
  $('schedule-timezone').value = schedule.timezone || state.config.timezone;
  $('schedule-task').value = schedule.task || '';
  procedureOptions($('schedule-skill'), state.skills, 'Choose a skill', schedule.skill_id || '');
  $('procedure-steps').replaceChildren();
  for (const step of schedule.steps || []) addProcedureStep(step);
  feedback('schedule-form-feedback', '');
  scheduleFields();
}

function renderSchedules() {
  if (!state || $('panel-schedules').hidden) return;
  const catalog = JSON.stringify([state.skills.map(({id, name, disabled}) => [id, name, disabled]), state.connections, state.config.model]);
  if (catalog !== procedureCatalogSignature) {
    procedureCatalogSignature = catalog;
    procedureOptions($('schedule-skill'), state.skills, 'Choose a skill');
    for (const row of procedureRows()) {
      procedureOptions(stepField(row, 'skill_id'), state.skills, 'Instructions only');
      procedureOptions(stepField(row, 'connection_id'), state.connections, 'Keep the current connection');
    }
    refreshProcedureSteps(true);
  }
  const filter = $('schedule-filter').value;
  const signature = JSON.stringify([state.schedules, state.active, filter, catalog]);
  if (signature === scheduleSignature) return;
  scheduleSignature = signature;
  const list = $('schedule-list'); list.replaceChildren();
  const all = state.schedules || [];
  const scheduled = all.filter(s => s.repeat !== 'manual');
  const enabled = scheduled.filter(s => s.enabled).length;
  const onDemand = all.length - scheduled.length;
  const summary = [`${all.length} total`, `${enabled} enabled`, `${scheduled.length - enabled} paused`];
  if (onDemand) summary.push(`${onDemand} on demand`);
  $('schedule-summary').textContent = summary.join(' · ');
  const schedules = {
    all,
    manual: all.filter(s => s.repeat === 'manual'),
    active: scheduled.filter(s => s.enabled),
    paused: scheduled.filter(s => !s.enabled),
    attention: all.filter(s => s.last_error)
  }[filter];
  if (!schedules.length) {
    list.append(el('p', all.length ? 'No procedures match this filter.' : 'No procedures yet.', 'empty-state'));
    return;
  }
  for (const schedule of schedules) {
    const card = el('article', undefined, 'schedule-card');
    card.dataset.scheduleId = schedule.id;
    card.append(el('strong', schedule.title));
    const trigger = schedule.repeat === 'manual' ? 'On demand' :
      [schedule.repeat === 'cron' ? schedule.cron : [schedule.repeat, schedule.date, schedule.time].filter(Boolean).join(' '), schedule.timezone].join(' · ');
    const stepCount = schedule.steps?.length || 0;
    const kind = schedule.kind === 'procedure' ? `${stepCount} ${stepCount === 1 ? 'step' : 'steps'}` : procedureKinds[schedule.kind];
    const timing = schedule.repeat === 'manual' ? [kind, trigger] : [schedule.enabled ? 'Enabled' : 'Paused', kind, trigger];
    card.append(el('p', timing.join(' · ')));
    if (schedule.next_run && schedule.enabled) card.append(el('p', 'Next: ' + new Date(schedule.next_run).toLocaleString(undefined, {timeZone: schedule.timezone}) + ' (' + schedule.timezone + ')'));
    if (schedule.last_status) card.append(el('p', 'Last run: ' + (statusNames[schedule.last_status] || schedule.last_status) + (schedule.last_run ? ' · ' + new Date(schedule.last_run).toLocaleString() : '')));
    if (schedule.last_error) card.append(el('p', schedule.last_error, 'feedback error'));
    const actions = el('div', undefined, 'schedule-actions');
    const controls = [['run', 'Run now'], ['open', 'Open chat'], ['edit', 'Edit'], ['delete', 'Delete']];
    if (schedule.repeat !== 'manual') controls.unshift(schedule.enabled ? ['pause', 'Pause'] : ['resume', 'Resume']);
    for (const [action, label] of controls) {
      const button = el('button', label, 'text-button'); button.type = 'button';
      button.disabled = action === 'run' && !!state.active || ['edit', 'resume', 'delete'].includes(action) && schedule.last_status === 'running';
      button.addEventListener('click', async () => {
        if (action === 'open') { $('settings-dialog').close(); selectChat(schedule.chat_id); return; }
        if (action === 'edit') {
          if ($('save-schedule').disabled) return;
          resetScheduleEditor(schedule);
          $('schedule-editor').open = true;
          $('schedule-title').focus();
          return;
        }
        if (action === 'delete' && !confirm('Delete “' + schedule.title + '”? Execution history is kept.')) return;
        await busy(button, action === 'run' ? 'Starting…' : 'Saving…', async () => {
          try {
            await api('schedules/' + encodeURIComponent(schedule.id), 'POST', {action});
            if (action === 'delete' && editingScheduleID === schedule.id) closeScheduleEditor();
            if (action === 'run' && schedule.kind === 'procedure') {
              $('settings-dialog').close();
              selectChat(schedule.chat_id);
            }
            feedback('schedules-feedback', action === 'run' ? 'Execution started.' : action === 'delete' ? 'Deleted.' : 'Procedure updated.');
            await refresh();
          } catch (error) { feedback('schedules-feedback', error.message, true); }
        });
      });
      actions.append(button);
    }
    card.append(actions);
    list.append(card);
  }
}

function closeScheduleEditor() {
  $('schedule-editor').open = false;
  resetScheduleEditor();
  $('schedule-editor-title').focus();
}

async function saveProcedure(event) {
  event.preventDefault();
  if ($('save-schedule').disabled) return;
  feedback('schedule-form-feedback', '');
  const kind = $('schedule-kind').value, repeat = $('schedule-repeat').value;
  const rows = kind === 'procedure' ? procedureRows() : [];
  const steps = rows.map(row => Object.fromEntries(['skill_id', 'task', 'connection_id', 'model'].map(field => [field, stepField(row, field).value.trim()])));
  const empty = steps.findIndex(step => !step.skill_id && !step.task);
  if (empty >= 0) {
    feedback('schedule-form-feedback', 'Choose a skill or enter instructions for step ' + (empty + 1) + '.', true);
    stepField(rows[empty], 'task').focus();
    return;
  }
  if (new TextEncoder().encode(steps.map(step => step.task).join('')).length > 12000) {
    feedback('schedule-form-feedback', 'Use up to 12,000 bytes of instructions across the steps.', true);
    return;
  }
  const input = {title: $('schedule-title').value, kind, repeat, timezone: $('schedule-timezone').value,
    cron: repeat === 'cron' ? $('schedule-cron').value : '', time: repeat === 'once' || repeat === 'daily' ? $('schedule-time').value : '',
    date: repeat === 'once' ? $('schedule-date').value : '', skill_id: kind === 'skill' ? $('schedule-skill').value : '',
    task: kind === 'task' || kind === 'skill' ? $('schedule-task').value : '', steps};
  const id = editingScheduleID;
  await busy($('save-schedule'), 'Saving…', async () => {
    $('schedule-form').inert = true;
    try {
      if (id) await api('schedules/' + encodeURIComponent(id), 'POST', {action: 'update', schedule: input});
      else {
        input.chat_id = chatID || '';
        const fingerprint = JSON.stringify(input);
        if (pendingSchedule?.fingerprint !== fingerprint) pendingSchedule = {fingerprint, id: crypto.randomUUID()};
        await api('schedules', 'POST', {...input, request_id: pendingSchedule.id});
      }
      closeScheduleEditor();
      feedback('schedules-feedback', id ? 'Procedure saved.' : 'Procedure created.');
      await refresh();
    } catch (error) { feedback('schedule-form-feedback', error.message, true); }
    finally { $('schedule-form').inert = false; }
  });
  $('save-schedule').textContent = editingScheduleID ? 'Save changes' : 'Create procedure';
}

function renderProcedureTrace(run, existing) {
  if (!run.procedure_steps?.length) return null;
  const trace = el('details', undefined, 'procedure-trace');
  trace.open = existing?.querySelector('.procedure-trace')?.open ?? run.status === 'running';
  const steps = run.procedure_steps;
  const done = steps.filter(step => step.status === 'completed').length;
  trace.append(el('summary', `${done} of ${steps.length} steps completed`));
  const list = el('ol', undefined, 'procedure-trace-list');
  steps.forEach((step, index) => {
    const name = step.skill_name || state.skills.find(skill => skill.id === step.skill_id)?.name || step.skill_id;
    const status = statusNames[step.status] || ({pending: 'Waiting', skipped: 'Skipped'}[step.status]) || step.status;
    const label = [`Step ${index + 1}`, name || 'Instructions', step.model, status].filter(Boolean).join(' · ');
    const item = el('li');
    if (step.result) {
      const result = el('details');
      result.open = existing?.querySelectorAll('.procedure-trace-list > li')[index]?.querySelector('details')?.open || false;
      result.append(el('summary', label), markdown(step.result));
      item.append(result);
    } else item.append(el('p', label));
    list.append(item);
  });
  trace.append(list);
  return trace;
}

function initProcedures() {
  $('show-schedules').addEventListener('click', () => showSettings('schedules'));
  $('schedule-filter').addEventListener('change', renderSchedules);
  $('schedule-kind').addEventListener('change', scheduleFields);
  $('schedule-repeat').addEventListener('change', scheduleFields);
  $('add-procedure-step').addEventListener('click', () => {
    if (procedureRows().length >= maxProcedureSteps) return;
    const row = addProcedureStep();
    refreshProcedureSteps();
    stepField(row, 'skill_id').focus();
  });
  $('cancel-schedule').addEventListener('click', closeScheduleEditor);
  $('schedule-form').addEventListener('submit', saveProcedure);
}
