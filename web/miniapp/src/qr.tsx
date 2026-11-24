import { useEffect, useRef, useState } from 'react';
import { Typography } from '@maxhub/max-ui';
import jsQR from 'jsqr';

type Detector = {
  detect: (source: ImageBitmapSource) => Promise<Array<{ rawValue?: string }>>;
};

function getDetector(): Detector | null {
  const Ctor = (window as unknown as { BarcodeDetector?: new (opts: { formats: string[] }) => Detector }).BarcodeDetector;
  if (!Ctor) return null;
  try {
    return new Ctor({ formats: ['qr_code'] });
  } catch {
    return null;
  }
}

function readWithJsQR(video: HTMLVideoElement, canvas: HTMLCanvasElement): string {
  const w = video.videoWidth;
  const h = video.videoHeight;
  if (!w || !h) return '';
  // Downscale for speed on phones; jsQR is CPU-bound.
  const maxW = 480;
  const scale = w > maxW ? maxW / w : 1;
  const cw = Math.max(1, Math.floor(w * scale));
  const ch = Math.max(1, Math.floor(h * scale));
  if (canvas.width !== cw || canvas.height !== ch) {
    canvas.width = cw;
    canvas.height = ch;
  }
  const ctx = canvas.getContext('2d', { willReadFrequently: true });
  if (!ctx) return '';
  ctx.drawImage(video, 0, 0, cw, ch);
  const image = ctx.getImageData(0, 0, cw, ch);
  const code = jsQR(image.data, image.width, image.height, { inversionAttempts: 'dontInvert' });
  return code?.data?.trim() ?? '';
}

export function QRScanner({
  onCode,
  busy = false,
}: {
  onCode: (code: string) => void;
  busy?: boolean;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const onCodeRef = useRef(onCode);
  const busyRef = useRef(busy);
  const lastCodeRef = useRef('');
  const [error, setError] = useState('');
  const [active, setActive] = useState(false);

  onCodeRef.current = onCode;
  busyRef.current = busy;

  useEffect(() => {
    let stopped = false;
    let stream: MediaStream | null = null;
    let timer = 0;
    let detecting = false;
    const detector = getDetector();
    const canvas = document.createElement('canvas');

    async function start() {
      if (!navigator.mediaDevices?.getUserMedia) {
        setError('Камера недоступна в этом браузере.');
        return;
      }
      try {
        stream = await navigator.mediaDevices.getUserMedia({
          audio: false,
          video: {
            facingMode: { ideal: 'environment' },
            width: { ideal: 1280 },
            height: { ideal: 720 },
          },
        });
        const video = videoRef.current;
        if (!video || stopped) {
          stream.getTracks().forEach((t) => t.stop());
          return;
        }
        video.srcObject = stream;
        video.setAttribute('playsinline', 'true');
        video.muted = true;
        await video.play();
        if (!stopped) setActive(true);

        const tick = () => {
          if (stopped) return;
          timer = window.setTimeout(() => void scan(), detector ? 400 : 250);
        };
        const scan = async () => {
          if (stopped) return;
          if (busyRef.current || detecting || video.readyState < HTMLMediaElement.HAVE_CURRENT_DATA) {
            tick();
            return;
          }
          detecting = true;
          try {
            let value = '';
            if (detector) {
              try {
                const codes = await detector.detect(video);
                value = codes.find((c) => c.rawValue)?.rawValue?.trim() ?? '';
              } catch {
                value = readWithJsQR(video, canvas);
              }
            } else {
              value = readWithJsQR(video, canvas);
            }
            if (value && value !== lastCodeRef.current && !busyRef.current) {
              lastCodeRef.current = value;
              onCodeRef.current(value);
            }
          } catch {
            /* frame skip */
          } finally {
            detecting = false;
            tick();
          }
        };
        tick();
      } catch {
        if (!stopped) setError('Не удалось открыть камеру. Разрешите доступ в настройках.');
      }
    }

    void start();
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      stream?.getTracks().forEach((t) => t.stop());
      const video = videoRef.current;
      if (video) video.srcObject = null;
    };
  }, []);

  useEffect(() => {
    if (!busy) lastCodeRef.current = '';
  }, [busy]);

  return (
    <div className="flex flex-col gap-3">
      <Typography.Text variant="body-strong">Сканер QR</Typography.Text>
      <Typography.Text variant="body" color="secondary">
        Наведите камеру на код на экране автомобиля.
      </Typography.Text>
      <div className="overflow-hidden rounded-2xl bg-black aspect-[3/4]">
        <video
          ref={videoRef}
          className="h-full w-full object-cover"
          playsInline
          muted
          autoPlay
        />
      </div>
      {error && (
        <Typography.Text variant="body" color="secondary">
          {error}
        </Typography.Text>
      )}
      {active && busy && (
        <Typography.Text variant="body" color="secondary">
          Привязка…
        </Typography.Text>
      )}
    </div>
  );
}
