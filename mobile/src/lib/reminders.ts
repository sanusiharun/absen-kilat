import AsyncStorage from '@react-native-async-storage/async-storage';
import * as Notifications from 'expo-notifications';
import { Platform } from 'react-native';

import { ReminderPreference, TodayState, Workday } from '@/src/api/endpoints';

const STORAGE_KEY = 'attendance-reminder-notification-ids';
const CHANNEL_ID = 'attendance-reminders';

Notifications.setNotificationHandler({
  handleNotification: async () => ({
    shouldPlaySound: true,
    shouldSetBadge: false,
    shouldShowBanner: true,
    shouldShowList: true,
  }),
});

async function ensureChannel() {
  if (Platform.OS !== 'android') return;
  await Notifications.setNotificationChannelAsync(CHANNEL_ID, {
    name: 'Pengingat absensi',
    importance: Notifications.AndroidImportance.DEFAULT,
  });
}

async function cancelOwnedSchedules() {
  const raw = await AsyncStorage.getItem(STORAGE_KEY);
  let ids: unknown = [];
  try {
    ids = raw ? (JSON.parse(raw) as unknown) : [];
  } catch {
    // A corrupt local bookkeeping value must not prevent disabling reminders.
  }
  if (Array.isArray(ids)) {
    await Promise.all(
      ids.filter((id): id is string => typeof id === 'string').map((id) =>
        Notifications.cancelScheduledNotificationAsync(id)
      )
    );
  }
  await AsyncStorage.removeItem(STORAGE_KEY);
}

function zonedParts(date: Date, timeZone: string) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    weekday: 'short',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(date);
  const value = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((part) => part.type === type)?.value ?? '';
  return {
    year: Number(value('year')),
    month: Number(value('month')),
    day: Number(value('day')),
    weekday: value('weekday').slice(0, 3).toLowerCase() as Workday,
    hour: Number(value('hour')),
    minute: Number(value('minute')),
    second: Number(value('second')),
  };
}

// Convert a wall-clock time in an IANA timezone into an absolute Date. Two
// passes handle offsets that differ from UTC, including daylight-saving zones.
function zonedDate(
  year: number,
  month: number,
  day: number,
  hour: number,
  minute: number,
  timeZone: string
) {
  const desiredUtc = Date.UTC(year, month - 1, day, hour, minute);
  let candidate = desiredUtc;
  for (let pass = 0; pass < 2; pass++) {
    const actual = zonedParts(new Date(candidate), timeZone);
    const actualUtc = Date.UTC(
      actual.year,
      actual.month - 1,
      actual.day,
      actual.hour,
      actual.minute,
      actual.second
    );
    candidate += desiredUtc - actualUtc;
  }
  return new Date(candidate);
}

async function permissionGranted() {
  await ensureChannel();
  const current = await Notifications.getPermissionsAsync();
  if (current.status === Notifications.PermissionStatus.GRANTED) return true;
  const requested = await Notifications.requestPermissionsAsync();
  return requested.status === Notifications.PermissionStatus.GRANTED;
}

export interface ReconcileReminderInput {
  preference: ReminderPreference;
  workdays: Workday[];
  today: TodayState;
  requestPermission?: boolean;
}

// Rebuild the issue-40 schedule whenever the app is opened/refocused. A
// one-shot schedule for today is intentional: only an opened app can reliably
// know that today's attendance has already been recorded.
export async function reconcileAttendanceReminder({
  preference,
  workdays,
  today,
  requestPermission = false,
}: ReconcileReminderInput): Promise<boolean> {
  await cancelOwnedSchedules();
  if (!preference.reminder_enabled) return false;

  const permission = await Notifications.getPermissionsAsync();
  if (
    permission.status !== Notifications.PermissionStatus.GRANTED &&
    (!requestPermission || !(await permissionGranted()))
  ) {
    return false;
  }

  const now = new Date();
  const localToday = zonedParts(now, preference.reminder_timezone);
  const configuredDays = new Set(workdays);
  if (!configuredDays.has(localToday.weekday) || today.checked_in) return true;

  const match = /^(\d{2}):(\d{2})$/.exec(preference.reminder_time);
  if (!match) return true;
  const triggerDate = zonedDate(
    localToday.year,
    localToday.month,
    localToday.day,
    Number(match[1]),
    Number(match[2]),
    preference.reminder_timezone
  );
  if (triggerDate <= now) return true;

  const id = await Notifications.scheduleNotificationAsync({
    content: {
      title: 'Pengingat absensi',
      body: 'Jangan lupa mencatat kehadiran hari ini.',
      sound: 'default',
      data: { kind: 'attendance-reminder' },
    },
    trigger: {
      type: Notifications.SchedulableTriggerInputTypes.DATE,
      date: triggerDate,
      channelId: Platform.OS === 'android' ? CHANNEL_ID : undefined,
    },
  });
  await AsyncStorage.setItem(STORAGE_KEY, JSON.stringify([id]));
  return true;
}

export async function disableAttendanceReminder() {
  await cancelOwnedSchedules();
}
