import { Ionicons } from '@expo/vector-icons';
import { useRouter } from 'expo-router';
import { useCallback, useEffect, useState } from 'react';
import {
  ActivityIndicator,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { checkpointApi, type Checkpoint } from '@/src/api/endpoints';
import { usePublicSettings } from '@/src/hooks/usePublicSettings';
import { checkpointDates, checkpointPayload, validateCheckpoint } from '@/src/lib/checkpoint';
import { notify, notifyError } from '@/src/lib/notify';
import { colors, spacing } from '@/src/theme';

const STATUS = {
  pending: { label: 'Menunggu', color: colors.warning, bg: colors.warningSoft },
  approved: { label: 'Disetujui', color: colors.success, bg: colors.successSoft },
  rejected: { label: 'Ditolak', color: colors.danger, bg: colors.dangerSoft },
};

function fmtDate(date: string): string {
  return new Date(`${date}T00:00:00`).toLocaleDateString('id-ID', {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
  });
}

function fmtTime(iso?: string): string {
  if (!iso) return '--:--';
  return new Date(iso).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' });
}

export default function CheckpointScreen() {
  const router = useRouter();
  const settings = usePublicSettings();
  const dates = checkpointDates(new Date());
  const [date, setDate] = useState(dates[0]);
  // null = belum diubah pengguna, pakai jam kerja dari pengaturan.
  const [checkInInput, setCheckIn] = useState<string | null>(null);
  const [checkOutInput, setCheckOut] = useState<string | null>(null);
  const checkIn = checkInInput ?? settings?.work_start ?? '';
  const checkOut = checkOutInput ?? settings?.work_end ?? '';
  const [reason, setReason] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [list, setList] = useState<Checkpoint[] | 'error' | null>(null);

  const load = useCallback(async () => {
    try {
      setList((await checkpointApi.list()).checkpoints);
    } catch {
      setList('error');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const submit = async () => {
    const form = { date, checkIn, checkOut, reason };
    const problem = validateCheckpoint(form, new Date());
    if (problem) {
      notify('Periksa isian', problem);
      return;
    }
    setSubmitting(true);
    try {
      await checkpointApi.submit(checkpointPayload(form));
      setReason('');
      void load();
      notify('Berhasil ✅', 'Pengajuan checkpoint dikirim dan menunggu persetujuan.');
    } catch (e) {
      notifyError(e instanceof Error ? e.message : 'Pengajuan gagal');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <SafeAreaView style={styles.safe} edges={['top']}>
      <View style={styles.header}>
        <Pressable
          onPress={() => router.back()}
          style={styles.back}
          accessibilityRole="button"
          accessibilityLabel="Kembali"
        >
          <Ionicons name="chevron-back" size={24} color={colors.text} />
        </Pressable>
        <Text style={styles.title}>Lupa Absen / Checkpoint</Text>
        <View style={styles.back} />
      </View>

      <ScrollView contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
        <Text style={styles.label}>Tanggal</Text>
        <View style={styles.chips}>
          {dates.map((d) => {
            const active = d === date;
            return (
              <Pressable
                key={d}
                style={[styles.chip, active && styles.chipActive]}
                onPress={() => setDate(d)}
                accessibilityRole="button"
                accessibilityState={{ selected: active }}
              >
                <Text style={[styles.chipText, active && styles.chipTextActive]}>{fmtDate(d)}</Text>
              </Pressable>
            );
          })}
        </View>

        <View style={styles.row}>
          <View style={styles.col}>
            <Text style={styles.label}>Jam Masuk</Text>
            <TextInput
              style={styles.input}
              value={checkIn}
              onChangeText={setCheckIn}
              placeholder="HH:MM"
              placeholderTextColor={colors.textMuted}
              accessibilityLabel="Jam masuk"
              maxLength={5}
            />
          </View>
          <View style={styles.col}>
            <Text style={styles.label}>Jam Keluar</Text>
            <TextInput
              style={styles.input}
              value={checkOut}
              onChangeText={setCheckOut}
              placeholder="HH:MM"
              placeholderTextColor={colors.textMuted}
              accessibilityLabel="Jam keluar"
              maxLength={5}
            />
          </View>
        </View>

        <Text style={styles.label}>Alasan (wajib)</Text>
        <TextInput
          style={[styles.input, styles.multiline]}
          value={reason}
          onChangeText={setReason}
          placeholder="Minimal 10 karakter"
          placeholderTextColor={colors.textMuted}
          accessibilityLabel="Alasan"
          multiline
        />

        <Pressable
          style={[styles.submit, submitting && styles.submitBusy]}
          onPress={submit}
          disabled={submitting}
          accessibilityRole="button"
        >
          {submitting ? (
            <ActivityIndicator color="#FFFFFF" />
          ) : (
            <Text style={styles.submitText}>Kirim Pengajuan</Text>
          )}
        </Pressable>

        <Text style={styles.section}>Pengajuan Saya</Text>
        {list === null ? (
          <ActivityIndicator color={colors.primary} />
        ) : list === 'error' ? (
          <Pressable onPress={load} accessibilityRole="button">
            <Text style={styles.muted}>Daftar gagal dimuat. Ketuk untuk coba lagi.</Text>
          </Pressable>
        ) : list.length === 0 ? (
          <Text style={styles.muted}>Belum ada pengajuan.</Text>
        ) : (
          list.map((c) => {
            const status = STATUS[c.status];
            return (
              <View key={c.id} style={styles.card}>
                <View style={styles.cardTop}>
                  <Text style={styles.cardDate}>{fmtDate(c.date)}</Text>
                  <View style={[styles.badge, { backgroundColor: status.bg }]}>
                    <Text style={[styles.badgeText, { color: status.color }]}>{status.label}</Text>
                  </View>
                </View>
                <Text style={styles.muted}>
                  {fmtTime(c.check_in_at)} – {fmtTime(c.check_out_at)}
                </Text>
                <Text style={styles.reason}>{c.reason}</Text>
                {c.status === 'rejected' && c.rejection_reason ? (
                  <Text style={styles.reject}>Alasan ditolak: {c.rejection_reason}</Text>
                ) : null}
              </View>
            );
          })
        )}
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: colors.bg },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.md,
  },
  back: { width: 32 },
  title: { fontSize: 18, fontWeight: '800', color: colors.text },
  content: { paddingHorizontal: spacing.lg, paddingBottom: spacing.xl, gap: spacing.sm },
  label: { fontSize: 13, fontWeight: '700', color: colors.text, marginTop: spacing.xs },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm },
  chip: {
    paddingHorizontal: spacing.md,
    paddingVertical: 10,
    borderRadius: 12,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.card,
  },
  chipActive: { backgroundColor: colors.primary, borderColor: colors.primary },
  chipText: { fontSize: 13, color: colors.text },
  chipTextActive: { color: '#FFFFFF', fontWeight: '700' },
  row: { flexDirection: 'row', gap: spacing.md },
  col: { flex: 1, gap: spacing.xs },
  input: {
    backgroundColor: colors.card,
    borderWidth: 1,
    borderColor: colors.border,
    borderRadius: 12,
    padding: spacing.md,
    fontSize: 15,
    color: colors.text,
  },
  multiline: { minHeight: 90, textAlignVertical: 'top' },
  submit: {
    backgroundColor: colors.primary,
    borderRadius: 14,
    paddingVertical: 14,
    alignItems: 'center',
    marginTop: spacing.sm,
  },
  submitBusy: { opacity: 0.6 },
  submitText: { color: '#FFFFFF', fontWeight: '800', fontSize: 15 },
  section: { fontSize: 15, fontWeight: '700', color: colors.text, marginTop: spacing.lg },
  muted: { fontSize: 13, color: colors.textMuted },
  card: {
    backgroundColor: colors.card,
    borderRadius: 16,
    borderWidth: 1,
    borderColor: colors.border,
    padding: spacing.md,
    gap: 6,
  },
  cardTop: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  cardDate: { fontSize: 15, fontWeight: '700', color: colors.text },
  badge: { paddingHorizontal: spacing.sm, paddingVertical: 5, borderRadius: 999 },
  badgeText: { fontSize: 12, fontWeight: '700' },
  reason: { fontSize: 13, color: colors.text },
  reject: { fontSize: 12, color: colors.danger },
});
