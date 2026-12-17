import { useEffect, useMemo } from 'react';
import Box from '@mui/material/Box';
import ButtonBase from '@mui/material/ButtonBase';
import { useForm, type UseFormRegister, type FieldErrors } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { buildTokens, typeMeta, NEUTRAL } from '@/styles/tokens';
import { Field, labelSx, PrimaryButton, Sym, TextArea, TextInput } from '@/components/ui';
import type { Role, TeamForUser } from '@/types';
import type { SheetProps } from '@/sheets/types';
import { canForTeam } from '@/utils/permissions';
import { eventFormSchema, type EventFormValues } from './eventFormSchema';
import { t } from '@/i18n';
import { useEventsQuery } from '../hooks/useEventQueries';

type Tokens = ReturnType<typeof buildTokens>;
type EventTypeValue = EventFormValues['type'];

const TYPE_LABEL_KEYS: Record<EventTypeValue, string> = {
  training: 'events.typeTraining',
  auftritt: 'events.typeAuftritt',
  event: 'events.typeEvent',
};

function EventTypeSelector({ type, onSelect }: { type: EventTypeValue; onSelect: (tp: EventTypeValue) => void }) {
  return (
    <Box sx={{ display: 'flex', gap: '8px' }}>
      {(['training', 'auftritt', 'event'] as const).map((tp) => {
        const meta = typeMeta(tp);
        const sel = type === tp;
        return (
          <ButtonBase
            key={tp}
            type="button"
            onClick={() => onSelect(tp)}
            aria-pressed={sel}
            sx={{
              flex: 1,
              display: 'flex',
              flexDirection: 'column',
              alignItems: 'center',
              gap: '4px',
              p: '11px 6px',
              borderRadius: '13px',
              cursor: 'pointer',
              fontSize: '12px',
              fontWeight: 600,
              border: '1.5px solid ' + (sel ? meta.color : NEUTRAL.line3),
              background: sel ? meta.bg : NEUTRAL.card,
              color: sel ? meta.color : NEUTRAL.secondary,
            }}
          >
            <Sym name={meta.icon} size={18} color={sel ? meta.color : NEUTRAL.secondary} />
            {t(TYPE_LABEL_KEYS[tp])}
          </ButtonBase>
        );
      })}
    </Box>
  );
}

const RESPONSE_MODE_DEFS: readonly { value: 'opt_in' | 'opt_out'; icon: string }[] = [
  { value: 'opt_in', icon: 'login' },
  { value: 'opt_out', icon: 'logout' },
];

function ResponseModeSelector({
  responseMode,
  tk,
  onSelect,
}: {
  responseMode: string | undefined;
  tk: Tokens;
  onSelect: (mode: 'opt_in' | 'opt_out') => void;
}) {
  return (
    <Box sx={{ display: 'flex', gap: '8px' }}>
      {RESPONSE_MODE_DEFS.map(({ value, icon }) => {
        const sel = responseMode === value;
        const label = value === 'opt_in' ? t('events.modeOptIn') : t('events.modeOptOut');
        const desc = value === 'opt_in' ? t('events.modeOptInDesc') : t('events.modeOptOutDesc');
        return (
          <ButtonBase
            key={value}
            type="button"
            onClick={() => onSelect(value)}
            aria-pressed={sel}
            sx={{
              flex: 1,
              display: 'flex',
              flexDirection: 'column',
              gap: '4px',
              p: '12px',
              borderRadius: '13px',
              cursor: 'pointer',
              textAlign: 'left',
              alignItems: 'stretch',
              justifyContent: 'flex-start',
              border: '1.5px solid ' + (sel ? tk.primary : NEUTRAL.line3),
              background: sel ? tk.primaryContainer : NEUTRAL.card,
            }}
          >
            <Box
              sx={{
                display: 'flex',
                alignItems: 'center',
                gap: '6px',
                fontSize: '13px',
                fontWeight: 700,
                color: sel ? tk.onPrimaryContainer : NEUTRAL.onSurfaceVariant,
              }}
            >
              <Sym name={icon} size={17} color={sel ? tk.onPrimaryContainer : NEUTRAL.onSurfaceVariant} />
              {label}
            </Box>
            <Box sx={{ fontSize: '11px', color: sel ? tk.onPrimaryContainer : NEUTRAL.faint, lineHeight: 1.4 }}>
              {desc}
            </Box>
          </ButtonBase>
        );
      })}
    </Box>
  );
}

/**
 * A single hours-or-minutes half of the cancellation lead-time duration:
 * a persistent unit label above the input (unlike a placeholder, it doesn't
 * disappear once the user types a value) plus an in-input unit suffix, so
 * the field reads as "2 Std." rather than a bare, ambiguous number box.
 */
function DurationPartField({
  unitLabel,
  unitSuffix,
  min,
  max,
  register,
}: {
  unitLabel: string;
  unitSuffix: string;
  min: string;
  max?: string;
  register: ReturnType<UseFormRegister<EventFormValues>>;
}) {
  return (
    <Box sx={{ flex: 1 }}>
      <Box sx={{ fontSize: '11px', fontWeight: 600, color: NEUTRAL.faint, mb: '4px' }}>{unitLabel}</Box>
      <Box sx={{ position: 'relative' }}>
        <TextInput
          type="number"
          min={min}
          max={max}
          aria-label={unitLabel}
          style={{ paddingRight: '44px' }}
          {...register}
        />
        <Box
          component="span"
          aria-hidden="true"
          sx={{
            position: 'absolute',
            right: '14px',
            top: '50%',
            transform: 'translateY(-50%)',
            fontSize: '13px',
            fontWeight: 600,
            color: NEUTRAL.faint,
            pointerEvents: 'none',
          }}
        >
          {unitSuffix}
        </Box>
      </Box>
    </Box>
  );
}

function CheckboxToggle({
  checked,
  tk,
  label,
  onToggle,
}: {
  checked: boolean;
  tk: Tokens;
  label: string;
  onToggle: () => void;
}) {
  return (
    <ButtonBase
      role="checkbox"
      aria-checked={checked}
      aria-label={label}
      onClick={onToggle}
      sx={{
        display: 'flex',
        alignItems: 'center',
        gap: '12px',
        width: '100%',
        p: '12px 14px',
        borderRadius: '13px',
        cursor: 'pointer',
        border: `1px solid ${NEUTRAL.line}`,
        background: NEUTRAL.sidebar,
        justifyContent: 'flex-start',
      }}
    >
      <Box
        component="span"
        sx={{
          width: '22px',
          height: '22px',
          borderRadius: '7px',
          background: checked ? tk.primary : NEUTRAL.card,
          border: '2px solid ' + (checked ? tk.primary : NEUTRAL.faint),
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          flex: '0 0 auto',
        }}
      >
        {checked ? <Sym name="check" size={16} color="#fff" /> : null}
      </Box>
      <Box component="span" sx={{ flex: 1, textAlign: 'left', fontSize: '14px', fontWeight: 500 }}>
        {label}
      </Box>
    </ButtonBase>
  );
}

const REPEAT_MODE_DEFS: readonly { value: 'weeks' | 'until'; labelKey: string }[] = [
  { value: 'weeks', labelKey: 'events.recurModeWeeks' },
  { value: 'until', labelKey: 'events.recurModeUntil' },
];

/** Toggle between "N weeks" and "until date" recurrence input -- mutually exclusive, so switching modes doesn't clear the field left behind (the unused one is simply not submitted/validated, see eventFormSchema's validateRecurring). */
function RepeatModeSelector({
  mode,
  tk,
  onSelect,
}: {
  mode: 'weeks' | 'until';
  tk: Tokens;
  onSelect: (mode: 'weeks' | 'until') => void;
}) {
  return (
    <Box sx={{ display: 'flex', gap: '8px' }}>
      {REPEAT_MODE_DEFS.map(({ value, labelKey }) => {
        const sel = mode === value;
        return (
          <ButtonBase
            key={value}
            type="button"
            onClick={() => onSelect(value)}
            aria-pressed={sel}
            sx={{
              flex: 1,
              p: '9px 10px',
              borderRadius: '11px',
              cursor: 'pointer',
              fontSize: '13px',
              fontWeight: 600,
              border: '1.5px solid ' + (sel ? tk.primary : NEUTRAL.line3),
              background: sel ? tk.primaryContainer : NEUTRAL.card,
              color: sel ? tk.onPrimaryContainer : NEUTRAL.secondary,
            }}
          >
            {t(labelKey)}
          </ButtonBase>
        );
      })}
    </Box>
  );
}

function RecurringSection({
  show,
  recurring,
  repeatMode,
  tk,
  register,
  errors,
  onToggle,
  onSelectRepeatMode,
}: {
  show: boolean;
  recurring: boolean;
  repeatMode: 'weeks' | 'until';
  tk: Tokens;
  register: UseFormRegister<EventFormValues>;
  errors: FieldErrors<EventFormValues>;
  onToggle: () => void;
  onSelectRepeatMode: (mode: 'weeks' | 'until') => void;
}) {
  if (!show) return null;
  return (
    <Box sx={{ borderTop: `1px solid ${NEUTRAL.line2}`, pt: '14px' }}>
      <ButtonBase
        role="switch"
        aria-checked={recurring}
        aria-label={t('events.recurWeekly')}
        onClick={onToggle}
        sx={{
          display: 'flex',
          alignItems: 'center',
          gap: '12px',
          width: '100%',
          p: '4px 2px',
          cursor: 'pointer',
          background: 'transparent',
          border: 'none',
          justifyContent: 'flex-start',
        }}
      >
        <Sym name="repeat" size={20} color={NEUTRAL.secondary} />
        <Box component="span" sx={{ flex: 1, textAlign: 'left', fontSize: '14px', fontWeight: 500 }}>
          {t('events.recurWeekly')}
        </Box>
        <Box
          component="span"
          sx={{
            width: '44px',
            height: '26px',
            borderRadius: '999px',
            background: recurring ? tk.primary : NEUTRAL.inputBorder,
            position: 'relative',
            flex: '0 0 auto',
          }}
        >
          <Box
            component="span"
            sx={{
              position: 'absolute',
              top: '3px',
              left: recurring ? '21px' : '3px',
              width: '20px',
              height: '20px',
              borderRadius: '50%',
              background: NEUTRAL.card,
              transition: 'left .2s',
            }}
          />
        </Box>
      </ButtonBase>
      {recurring ? (
        <Box sx={{ mt: '10px', display: 'flex', flexDirection: 'column', gap: '10px' }}>
          <RepeatModeSelector mode={repeatMode} tk={tk} onSelect={onSelectRepeatMode} />
          {repeatMode === 'until' ? (
            <Field
              label={t('events.recurEndDate')}
              error={!!errors.repeatEndDate}
              errorText={errors.repeatEndDate?.message}
            >
              <TextInput type="date" {...register('repeatEndDate')} />
            </Field>
          ) : (
            <Field
              label={t('events.recurWeeks')}
              error={!!errors.repeatWeeks}
              errorText={errors.repeatWeeks?.message}
            >
              <TextInput type="number" min="2" max="26" {...register('repeatWeeks')} />
            </Field>
          )}
        </Box>
      ) : null}
    </Box>
  );
}

function NominatedRolesSelector({
  roles,
  selectedIds,
  onToggle,
}: {
  roles: Role[];
  selectedIds: string[];
  onToggle: (roleId: string) => void;
}) {
  return (
    <Box sx={{ borderTop: `1px solid ${NEUTRAL.line2}`, pt: '14px' }}>
      <Box sx={labelSx}>{t('events.nominatedRoles')}</Box>
      <Box sx={{ fontSize: '12px', color: NEUTRAL.faint, m: '-2px 0 9px', lineHeight: 1.45 }}>
        {t('events.nominatedRolesHint')}
      </Box>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
        {roles.map((r) => {
          const sel = selectedIds.includes(r.id);
          return (
            <ButtonBase
              key={r.id}
              role="checkbox"
              aria-checked={sel}
              aria-label={r.name}
              onClick={() => onToggle(r.id)}
              sx={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: '7px',
                p: '8px 13px',
                borderRadius: '999px',
                cursor: 'pointer',
                fontSize: '13px',
                fontWeight: 600,
                border: '1.5px solid ' + (sel ? r.color : NEUTRAL.inputBorder),
                background: sel ? r.color + '1A' : NEUTRAL.card,
                color: sel ? r.color : NEUTRAL.faint,
              }}
            >
              <Box
                component="span"
                sx={{ width: '9px', height: '9px', borderRadius: '50%', background: sel ? r.color : NEUTRAL.faint }}
              />
              {r.name}
              {sel ? <Sym name="check" size={16} color={r.color} /> : null}
            </ButtonBase>
          );
        })}
      </Box>
    </Box>
  );
}

/**
 * Optional, secondary multi-team picker (see design.md's "Creation UI"
 * decision): offers only teams where the creator holds events:write --
 * the server re-validates regardless, but there is no point offering a pick
 * that's certain to 403. Renders nothing when there are no eligible other
 * teams, so a user in only one team never sees this section at all.
 */
// computeCrossTeamPickerLocked reports whether the cross-team picker should
// be disabled: true only when editing (never on create, which has no prior
// target set to protect) an event whose current crossTeamIds includes a
// team not in eligibleTeams -- i.e. the user has no events:write there, so
// they can't safely toggle anything else without risking that team's access
// (see CrossTeamPicker's own comment for the full reasoning). Split out of
// EventFormSheet as a pure function purely to keep that component's
// cyclomatic complexity under the repo's ESLint threshold.
function computeCrossTeamPickerLocked(
  mode: 'edit' | 'view' | 'create' | undefined,
  formInitial: EventFormValues,
  eligibleTeams: TeamForUser[],
): boolean {
  if (mode !== 'edit') return false;
  return (formInitial.crossTeamIds || []).some((id) => !eligibleTeams.some((team) => team.id === id));
}

function CrossTeamPicker({
  eligibleTeams,
  selectedIds,
  onToggle,
  locked,
}: {
  eligibleTeams: TeamForUser[];
  selectedIds: string[];
  onToggle: (teamId: string) => void;
  // True when this event already targets a team the current user has no
  // events:write in (so it isn't offered as a toggleable chip at all). The
  // server validates write across the *entire* resulting crossTeamIds set on
  // every change (see UpdateEventRequest's doc comment) -- letting the user
  // toggle only the visible/eligible chips would either silently drop that
  // inaccessible team's access the moment anything else changes (never
  // included in the submitted set again) or resubmit it unchanged and still
  // 403 (the user can't attest to a team they don't manage). Neither is
  // fixable from the picker alone, so editing is disabled here entirely
  // rather than risk the former.
  locked: boolean;
}) {
  if (!eligibleTeams.length) return null;
  return (
    <Box sx={{ borderTop: `1px solid ${NEUTRAL.line2}`, pt: '14px' }}>
      <Box sx={labelSx}>{t('events.crossTeamPicker')}</Box>
      <Box sx={{ fontSize: '12px', color: NEUTRAL.faint, m: '-2px 0 9px', lineHeight: 1.45 }}>
        {locked ? t('events.crossTeamPickerLockedHint') : t('events.crossTeamPickerHint')}
      </Box>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '8px', opacity: locked ? 0.5 : 1 }}>
        {eligibleTeams.map((team) => {
          const sel = selectedIds.includes(team.id);
          return (
            <ButtonBase
              key={team.id}
              role="checkbox"
              aria-checked={sel}
              aria-label={team.name}
              aria-disabled={locked}
              disabled={locked}
              onClick={() => {
                if (!locked) onToggle(team.id);
              }}
              sx={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: '7px',
                p: '8px 13px',
                borderRadius: '999px',
                cursor: 'pointer',
                fontSize: '13px',
                fontWeight: 600,
                border: '1.5px solid ' + (sel ? NEUTRAL.secondary : NEUTRAL.inputBorder),
                background: sel ? NEUTRAL.line2 : NEUTRAL.card,
                color: sel ? NEUTRAL.onSurfaceVariant : NEUTRAL.faint,
              }}
            >
              <Sym name="groups" size={15} color={sel ? NEUTRAL.onSurfaceVariant : NEUTRAL.faint} />
              {team.name}
              {sel ? <Sym name="check" size={16} color={NEUTRAL.onSurfaceVariant} /> : null}
            </ButtonBase>
          );
        })}
      </Box>
    </Box>
  );
}

function SeriesEditSubmit({
  tk,
  disabled,
  onSubmitSingle,
  onSubmitSeries,
}: {
  tk: Tokens;
  disabled: boolean;
  onSubmitSingle: () => void;
  onSubmitSeries: () => void;
}) {
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '9px', mt: '4px' }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: '7px', fontSize: '12px', color: NEUTRAL.secondary, fontWeight: 600 }}>
        <Sym name="repeat" size={16} color={NEUTRAL.faint} />
        {t('events.seriesHint')}
      </Box>
      <Box sx={{ display: 'flex', gap: '10px' }}>
        <ButtonBase
          type="button"
          onClick={onSubmitSingle}
          disabled={disabled}
          sx={{
            flex: 1,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            gap: '8px',
            p: '13px',
            borderRadius: '13px',
            border: '1px solid ' + tk.primary,
            background: NEUTRAL.card,
            color: tk.primary,
            fontWeight: 700,
            fontSize: '14px',
            cursor: 'pointer',
          }}
        >
          <Sym name="event" size={18} color={tk.primary} />
          {t('events.seriesSingle')}
        </ButtonBase>
        <ButtonBase
          type="button"
          onClick={onSubmitSeries}
          disabled={disabled}
          sx={{
            flex: 1,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            gap: '8px',
            p: '13px',
            borderRadius: '13px',
            border: 'none',
            background: tk.primary,
            color: tk.onPrimary,
            fontWeight: 700,
            fontSize: '14px',
            cursor: 'pointer',
          }}
        >
          <Sym name="repeat" size={18} color={tk.onPrimary} />
          {t('events.seriesAll')}
        </ButtonBase>
      </Box>
    </Box>
  );
}

export function EventFormSheet({ app, sheet }: SheetProps) {
  const { state } = app;
  const tk = buildTokens(state.primaryColor);

  const {
    register,
    handleSubmit,
    setValue,
    watch,
    trigger,
    formState: { errors, isSubmitting },
  } = useForm<EventFormValues>({
    resolver: zodResolver(eventFormSchema),
    mode: 'onBlur',
    defaultValues: sheet.formInitial as EventFormValues,
  });

  // Whether the end time may precede the start time depends on the date
  // fields (a multi-day event ends on its last day), which validate on their
  // own blur -- re-check the end time when they change, so a stale "end must
  // be after start" message disappears (or appears) right away instead of
  // only on submit.
  const multiDayEndDateVal = watch('multiDayEndDate');
  const dateForEndCheck = watch('date');
  const endTVal = watch('endT');
  useEffect(() => {
    if (endTVal) void trigger('endT');
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only the date fields should re-trigger it
  }, [multiDayEndDateVal, dateForEndCheck]);

  const type = watch('type');
  const responseMode = watch('responseMode');
  const meetTimeMandatory = watch('meetTimeMandatory');
  const excludeFromStats = watch('excludeFromStats');
  const recurring = watch('recurring');
  const repeatMode = watch('repeatMode') || 'weeks';
  const nominatedRoleIds = watch('nominatedRoleIds') || [];
  const crossTeamIds = watch('crossTeamIds') || [];
  const seriesId = watch('seriesId');
  const titleVal = watch('title');
  const dateVal = watch('date');
  const canSubmit = !!titleVal?.trim() && !!dateVal;

  const toggleRole = (roleId: string) => {
    const next = nominatedRoleIds.includes(roleId)
      ? nominatedRoleIds.filter((id) => id !== roleId)
      : [...nominatedRoleIds, roleId];
    setValue('nominatedRoleIds', next, { shouldValidate: true });
  };

  // Every other team the user holds events:write in -- the owning team
  // (state.activeTeamId, always where this sheet is opened from) is excluded
  // since it's implicit, not an "additional" target.
  const eligibleCrossTeams = useMemo(
    () => state.teams.filter((team) => team.id !== state.activeTeamId && canForTeam(team, 'events', 'write')),
    [state.teams, state.activeTeamId],
  );
  // True when editing an event that already targets a team not in
  // eligibleCrossTeams above (the user has no events:write there) -- see
  // CrossTeamPicker's own comment for why the picker is disabled rather than
  // silently dropping or resubmitting that team.
  const crossTeamPickerLocked = useMemo(
    () => computeCrossTeamPickerLocked(sheet.mode, sheet.formInitial as EventFormValues, eligibleCrossTeams),
    [sheet.mode, sheet.formInitial, eligibleCrossTeams],
  );
  const toggleCrossTeam = (teamId: string) => {
    const next = crossTeamIds.includes(teamId)
      ? crossTeamIds.filter((id) => id !== teamId)
      : [...crossTeamIds, teamId];
    setValue('crossTeamIds', next, { shouldValidate: true });
  };

  const onSubmit = async (values: EventFormValues, scope: 'single' | 'series' = 'single') => {
    try {
      await app.saveEvent(values, scope);
    } catch {
      // Ignored
    }
  };

  const showSeriesButtons = sheet.mode === 'edit' && !!seriesId;
  const submitting = isSubmitting || app.state.savingEvent;

  // Reuses the events list already cached for the calendar/list view (same
  // query key) -- no extra request in the common case of opening this sheet
  // from a page that has already loaded it.
  const { data: knownEvents } = useEventsQuery(app.api, state.activeTeamId);
  const locationSuggestions = useMemo(() => {
    const seen = new Set<string>();
    const out: string[] = [];
    for (const ev of knownEvents ?? []) {
      const loc = ev.location.trim();
      if (loc && !seen.has(loc.toLowerCase())) {
        seen.add(loc.toLowerCase());
        out.push(loc);
      }
    }
    return out;
  }, [knownEvents]);

  return (
    <Box
      component="form"
      onSubmit={handleSubmit((v) => onSubmit(v, 'single'))}
      sx={{ display: 'flex', flexDirection: 'column', gap: '16px' }}
    >
      <Box>
        <Box sx={labelSx}>{t('events.eventType')}</Box>
        <EventTypeSelector type={type} onSelect={(tp) => setValue('type', tp, { shouldValidate: true })} />
      </Box>
      <CheckboxToggle
        checked={!!excludeFromStats}
        tk={tk}
        label={t('events.excludeFromStats')}
        onToggle={() => setValue('excludeFromStats', !excludeFromStats, { shouldValidate: true })}
      />
      <Field label={t('events.fieldTitle')} required error={!!errors.title} errorText={errors.title?.message}>
        <TextInput placeholder={t('events.fieldTitlePlaceholder')} maxLength={255} {...register('title')} />
      </Field>
      <Box sx={{ display: 'flex', gap: '10px' }}>
        <Field label={t('events.fieldDate')} required error={!!errors.date} errorText={errors.date?.message}>
          <TextInput type="date" {...register('date')} />
        </Field>
        {!recurring ? (
          <Field
            label={t('events.fieldMultiDayEndDate')}
            error={!!errors.multiDayEndDate}
            errorText={errors.multiDayEndDate?.message}
          >
            <TextInput type="date" min={dateVal} {...register('multiDayEndDate')} />
          </Field>
        ) : null}
      </Box>
      <Box sx={{ display: 'flex', gap: '10px' }}>
        <Field label={t('events.fieldMeetTime')} error={!!errors.meetT} errorText={errors.meetT?.message}>
          <TextInput type="time" {...register('meetT')} />
        </Field>
        <Field label={t('events.fieldStartTime')} error={!!errors.startT} errorText={errors.startT?.message}>
          <TextInput type="time" {...register('startT')} />
        </Field>
        <Field label={t('events.fieldEndTime')} error={!!errors.endT} errorText={errors.endT?.message}>
          <TextInput type="time" {...register('endT')} />
        </Field>
      </Box>
      <CheckboxToggle
        checked={!!meetTimeMandatory}
        tk={tk}
        label={t('events.meetTimeMandatory')}
        onToggle={() => setValue('meetTimeMandatory', !meetTimeMandatory, { shouldValidate: true })}
      />
      <Box>
        <Box sx={labelSx}>{t('events.responseMode')}</Box>
        <ResponseModeSelector
          responseMode={responseMode}
          tk={tk}
          onSelect={(mode) => setValue('responseMode', mode, { shouldValidate: true })}
        />
      </Box>
      <NominatedRolesSelector roles={state.roles} selectedIds={nominatedRoleIds} onToggle={toggleRole} />
      <CrossTeamPicker
        eligibleTeams={eligibleCrossTeams}
        selectedIds={crossTeamIds}
        onToggle={toggleCrossTeam}
        locked={crossTeamPickerLocked}
      />
      <Field label={t('events.fieldLocation')} error={!!errors.location} errorText={errors.location?.message}>
        <TextInput
          placeholder={t('events.fieldLocationPlaceholder')}
          maxLength={255}
          list="event-location-suggestions"
          {...register('location')}
        />
        <datalist id="event-location-suggestions">
          {locationSuggestions.map((loc) => (
            <option key={loc} value={loc} />
          ))}
        </datalist>
      </Field>
      <Field label={t('events.fieldNote')} error={!!errors.note} errorText={errors.note?.message}>
        <TextArea
          placeholder={t('events.fieldNotePlaceholder')}
          minHeight={64}
          maxLength={10000}
          {...register('note')}
        />
      </Field>
      <Field label={t('events.fieldCancelLeadTime')} error={!!errors.cancelLeadHours || !!errors.cancelLeadMinutes}>
        <Box sx={{ display: 'flex', gap: '10px' }}>
          <DurationPartField
            unitLabel={t('events.fieldCancelLeadHours')}
            unitSuffix={t('events.fieldCancelLeadHoursShort')}
            min="0"
            register={register('cancelLeadHours')}
          />
          <DurationPartField
            unitLabel={t('events.fieldCancelLeadMinutes')}
            unitSuffix={t('events.fieldCancelLeadMinutesShort')}
            min="0"
            max="59"
            register={register('cancelLeadMinutes')}
          />
        </Box>
      </Field>
      <Box sx={{ fontSize: '12px', color: NEUTRAL.faint, m: '-10px 2px 0', lineHeight: 1.45 }}>
        {t('events.fieldCancelLeadTimeHint')}
      </Box>
      <RecurringSection
        show={sheet.mode === 'create'}
        recurring={!!recurring}
        repeatMode={repeatMode}
        tk={tk}
        register={register}
        errors={errors}
        onToggle={() => {
          const next = !recurring;
          setValue('recurring', next, { shouldValidate: true });
          // The multi-day end-date field is unmounted (not unregistered) while
          // recurring is on, so react-hook-form keeps its stale value -- left
          // as-is, that value would still fail eventFormSchema's "not both
          // recurring and multiDayEndDate" check on submit, with no visible
          // error since the field itself is no longer rendered to show it.
          if (next) setValue('multiDayEndDate', '', { shouldValidate: true });
        }}
        onSelectRepeatMode={(mode) => setValue('repeatMode', mode, { shouldValidate: true })}
      />
      {showSeriesButtons ? (
        <SeriesEditSubmit
          tk={tk}
          disabled={submitting}
          onSubmitSingle={handleSubmit((v) => onSubmit(v, 'single'))}
          onSubmitSeries={handleSubmit((v) => onSubmit(v, 'series'))}
        />
      ) : (
        <PrimaryButton
          label={sheet.mode === 'edit' ? t('events.saveChanges') : t('events.createEvent')}
          onClick={handleSubmit((v) => onSubmit(v, 'single'))}
          busy={submitting}
          disabled={!canSubmit}
        />
      )}
    </Box>
  );
}
