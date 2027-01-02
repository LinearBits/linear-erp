/**
 * Lightweight Web Audio cues for tactile POS feedback (scan hit, scan miss,
 * completed sale, safe-drop alert). Zero external audio assets; fails silently
 * in environments without Web Audio (tests, muted kiosks, strict autoplay).
 */

export type PosCue = 'scan-ok' | 'scan-miss' | 'sale-done' | 'tap' | 'alert';

interface PosAudioHost {
  __lbPosAudioCtx?: AudioContext;
  webkitAudioContext?: typeof AudioContext;
}

function audioContext(): AudioContext | null {
  if (typeof window === 'undefined') return null;
  const host = window as unknown as PosAudioHost;
  const Ctor = window.AudioContext ?? host.webkitAudioContext;
  if (!Ctor) return null;
  try {
    if (!host.__lbPosAudioCtx || host.__lbPosAudioCtx.state === 'closed') {
      host.__lbPosAudioCtx = new Ctor();
    }
    if (host.__lbPosAudioCtx.state === 'suspended') {
      void host.__lbPosAudioCtx.resume();
    }
    return host.__lbPosAudioCtx;
  } catch {
    return null;
  }
}

function playTone(
  ctx: AudioContext,
  freq: number,
  startOffset: number,
  duration: number,
  type: OscillatorType,
  gainPeak: number,
): void {
  const now = ctx.currentTime + startOffset;
  const osc = ctx.createOscillator();
  const gain = ctx.createGain();
  osc.type = type;
  osc.frequency.setValueAtTime(freq, now);
  gain.gain.setValueAtTime(0.0001, now);
  gain.gain.exponentialRampToValueAtTime(gainPeak, now + 0.008);
  gain.gain.exponentialRampToValueAtTime(0.0001, now + duration);
  osc.connect(gain);
  gain.connect(ctx.destination);
  osc.start(now);
  osc.stop(now + duration + 0.01);
}

export function playPosCue(cue: PosCue, enabled: boolean): void {
  if (!enabled) return;
  const ctx = audioContext();
  if (!ctx) return;
  try {
    switch (cue) {
      case 'scan-ok':
        playTone(ctx, 1320, 0, 0.065, 'sine', 0.08);
        break;
      case 'scan-miss':
        playTone(ctx, 220, 0, 0.11, 'sawtooth', 0.06);
        playTone(ctx, 180, 0.12, 0.14, 'sawtooth', 0.06);
        break;
      case 'sale-done':
        playTone(ctx, 880, 0, 0.08, 'triangle', 0.08);
        playTone(ctx, 1318.5, 0.08, 0.14, 'triangle', 0.09);
        break;
      case 'alert':
        playTone(ctx, 520, 0, 0.09, 'sine', 0.07);
        playTone(ctx, 420, 0.1, 0.11, 'sine', 0.07);
        break;
      case 'tap':
        playTone(ctx, 640, 0, 0.025, 'sine', 0.03);
        break;
    }
  } catch {
    // Ignore audio scheduling errors in restricted browser contexts.
  }
}
