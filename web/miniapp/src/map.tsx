import { useEffect, useMemo, useRef, useState } from 'react';

const TILE = 256;

function project(lat: number, lng: number, zoom: number) {
  const scale = 2 ** zoom;
  const x = ((lng + 180) / 360) * scale;
  const rad = (lat * Math.PI) / 180;
  const y = ((1 - Math.log(Math.tan(rad) + 1 / Math.cos(rad)) / Math.PI) / 2) * scale;
  return { x, y };
}

function unproject(x: number, y: number, zoom: number) {
  const scale = 2 ** zoom;
  const lng = (x / scale) * 360 - 180;
  const n = Math.PI - (2 * Math.PI * y) / scale;
  const lat = (180 / Math.PI) * Math.atan(Math.sinh(n));
  return { lat: Math.max(-85, Math.min(85, lat)), lng };
}

function fit(path: [number, number][], width: number, height: number) {
  let minLat = path[0][0];
  let maxLat = path[0][0];
  let minLng = path[0][1];
  let maxLng = path[0][1];
  for (const [lat, lng] of path) {
    minLat = Math.min(minLat, lat);
    maxLat = Math.max(maxLat, lat);
    minLng = Math.min(minLng, lng);
    maxLng = Math.max(maxLng, lng);
  }
  const lat = (minLat + maxLat) / 2;
  const lng = (minLng + maxLng) / 2;
  let zoom = 12;
  for (let z = 17; z >= 12; z -= 1) {
    const a = project(maxLat, minLng, z);
    const b = project(minLat, maxLng, z);
    if (Math.abs(a.x - b.x) * TILE < width - 28 && Math.abs(a.y - b.y) * TILE < height - 28) {
      zoom = z;
      break;
    }
  }
  return { lat, lng, zoom };
}

export function PlaceMap({
  lat,
  lng,
  zoom,
  path,
  gesture,
  onZoom,
}: {
  lat: number;
  lng: number;
  zoom: number;
  path?: [number, number][];
  gesture?: boolean;
  onZoom?: (zoom: number) => void;
}) {
  const frame = useRef<HTMLDivElement>(null);
  const [box, setBox] = useState({ w: 0, h: 0 });
  const [liveZoom, setLiveZoom] = useState(zoom);
  const [center, setCenter] = useState<{ lat: number; lng: number } | null>(null);
  const liveRef = useRef(zoom);
  const centerRef = useRef({ lat, lng });
  const pinching = useRef(false);
  const dragging = useRef(false);
  const hasPath = Boolean(path && path.length > 1);
  liveRef.current = liveZoom;
  if (center) centerRef.current = center;

  useEffect(() => {
    const node = frame.current;
    if (!node) return;
    const read = () => setBox({ w: node.clientWidth, h: node.clientHeight });
    read();
    const observer = new ResizeObserver(read);
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (hasPath || pinching.current || dragging.current) return;
    setLiveZoom(zoom);
  }, [hasPath, zoom]);

  useEffect(() => {
    if (!gesture || box.w < 1 || center) return;
    if (path && path.length > 1) {
      const next = fit(path, box.w, box.h);
      setCenter({ lat: next.lat, lng: next.lng });
      setLiveZoom(next.zoom);
      return;
    }
    setCenter({ lat, lng });
  }, [box.h, box.w, center, gesture, lat, lng, path]);

  useEffect(() => {
    const node = frame.current;
    if (!node || !gesture) return;
    const distance = (touches: TouchList) => {
      const dx = touches[0].clientX - touches[1].clientX;
      const dy = touches[0].clientY - touches[1].clientY;
      return Math.hypot(dx, dy) || 1;
    };
    const shift = (dx: number, dy: number) => {
      const z = Math.max(0, Math.floor(liveRef.current));
      const factor = 2 ** (liveRef.current - z) || 1;
      const cur = centerRef.current;
      const point = project(cur.lat, cur.lng, z);
      const next = unproject(point.x - dx / factor / TILE, point.y - dy / factor / TILE, z);
      centerRef.current = next;
      setCenter(next);
    };
    let pinch: { dist: number; zoom: number } | null = null;
    let drag: { id: number; x: number; y: number } | null = null;
    const start = (event: TouchEvent) => {
      if (event.touches.length === 2) {
        pinching.current = true;
        drag = null;
        dragging.current = false;
        pinch = { dist: distance(event.touches), zoom: liveRef.current };
      }
    };
    const move = (event: TouchEvent) => {
      if (event.cancelable) event.preventDefault();
      if (event.touches.length === 2 && pinch) {
        const next = Math.min(18, Math.max(3, pinch.zoom + Math.log2(distance(event.touches) / pinch.dist)));
        liveRef.current = next;
        setLiveZoom(next);
      }
    };
    const end = () => {
      pinch = null;
      if (pinching.current) {
        pinching.current = false;
        const rounded = Math.round(liveRef.current);
        setLiveZoom(rounded);
        onZoom?.(rounded);
      }
    };
    const pointerDown = (event: PointerEvent) => {
      if (pinching.current || drag) return;
      drag = { id: event.pointerId, x: event.clientX, y: event.clientY };
      dragging.current = true;
      try {
        node.setPointerCapture(event.pointerId);
      } catch {
        /* the pointer can leave the map without capture */
      }
    };
    const pointerMove = (event: PointerEvent) => {
      if (!drag || drag.id !== event.pointerId || pinching.current) return;
      if (event.cancelable) event.preventDefault();
      const dx = event.clientX - drag.x;
      const dy = event.clientY - drag.y;
      drag = { id: drag.id, x: event.clientX, y: event.clientY };
      if (dx || dy) shift(dx, dy);
    };
    const pointerUp = (event: PointerEvent) => {
      if (!drag || drag.id !== event.pointerId) return;
      drag = null;
      dragging.current = false;
    };
    const wheel = (event: WheelEvent) => {
      event.preventDefault();
      const next = Math.min(18, Math.max(3, Math.round(liveRef.current + (event.deltaY < 0 ? 1 : -1))));
      setLiveZoom(next);
      onZoom?.(next);
    };
    node.addEventListener('touchstart', start, { passive: true });
    node.addEventListener('touchmove', move, { passive: false });
    node.addEventListener('touchend', end);
    node.addEventListener('touchcancel', end);
    node.addEventListener('pointerdown', pointerDown);
    node.addEventListener('pointermove', pointerMove);
    node.addEventListener('pointerup', pointerUp);
    node.addEventListener('pointercancel', pointerUp);
    node.addEventListener('wheel', wheel, { passive: false });
    return () => {
      node.removeEventListener('touchstart', start);
      node.removeEventListener('touchmove', move);
      node.removeEventListener('touchend', end);
      node.removeEventListener('touchcancel', end);
      node.removeEventListener('pointerdown', pointerDown);
      node.removeEventListener('pointermove', pointerMove);
      node.removeEventListener('pointerup', pointerUp);
      node.removeEventListener('pointercancel', pointerUp);
      node.removeEventListener('wheel', wheel);
    };
  }, [gesture, onZoom]);

  const fitted = !gesture && hasPath && box.w > 0 ? fit(path!, box.w, box.h) : null;
  const viewLat = gesture && center ? center.lat : (fitted?.lat ?? lat);
  const viewLng = gesture && center ? center.lng : (fitted?.lng ?? lng);
  const clampedZoom = Math.min(18, Math.max(3, gesture ? liveZoom : (fitted?.zoom ?? zoom)));
  const viewZoom = gesture ? Math.floor(clampedZoom) : (fitted?.zoom ?? Math.floor(clampedZoom));
  const scale = gesture ? 2 ** (clampedZoom - viewZoom) : 1;
  const pad = gesture ? 1 : 0;

  const tiles = useMemo(() => {
    if (box.w < 1 || box.h < 1) return [];
    const point = project(viewLat, viewLng, viewZoom);
    const originX = box.w / 2 - point.x * TILE;
    const originY = box.h / 2 - point.y * TILE;
    const max = 2 ** viewZoom;
    const xStart = Math.floor(-originX / TILE) - pad;
    const xEnd = Math.ceil((box.w - originX) / TILE) - 1 + pad;
    const yStart = Math.floor(-originY / TILE) - pad;
    const yEnd = Math.ceil((box.h - originY) / TILE) - 1 + pad;
    const out: { key: string; src: string; left: number; top: number }[] = [];
    for (let ty = yStart; ty <= yEnd; ty += 1) {
      if (ty < 0 || ty >= max) continue;
      for (let tx = xStart; tx <= xEnd; tx += 1) {
        const wrapped = ((tx % max) + max) % max;
        out.push({
          key: `${viewZoom}-${tx}-${ty}`,
          src: `https://tile.openstreetmap.org/${viewZoom}/${wrapped}/${ty}.png`,
          left: originX + tx * TILE,
          top: originY + ty * TILE,
        });
      }
    }
    return out;
  }, [box.h, box.w, pad, viewLat, viewLng, viewZoom]);

  const line = useMemo(() => {
    if (!hasPath || box.w < 1) return '';
    const point = project(viewLat, viewLng, viewZoom);
    const originX = box.w / 2 - point.x * TILE;
    const originY = box.h / 2 - point.y * TILE;
    return path!
      .map(([la, ln]) => {
        const spot = project(la, ln, viewZoom);
        return `${originX + spot.x * TILE},${originY + spot.y * TILE}`;
      })
      .join(' ');
  }, [box.h, box.w, hasPath, path, viewLat, viewLng, viewZoom]);

  const pin = useMemo(() => {
    if (hasPath || box.w < 1) return null;
    const point = project(viewLat, viewLng, viewZoom);
    const originX = box.w / 2 - point.x * TILE;
    const originY = box.h / 2 - point.y * TILE;
    const spot = project(lat, lng, viewZoom);
    return { left: originX + spot.x * TILE, top: originY + spot.y * TILE };
  }, [box.h, box.w, hasPath, lat, lng, viewLat, viewLng, viewZoom]);

  return (
    <div ref={frame} className={gesture ? 'place place-live' : 'place'}>
      <div className="place-layer" style={{ transform: `scale(${scale})` }}>
        {tiles.map((tile) => (
          <img key={tile.key} alt="" draggable={false} src={tile.src} style={{ left: tile.left, top: tile.top }} />
        ))}
        {line && (
          <svg className="track" viewBox={`0 0 ${box.w} ${box.h}`}>
            <polyline points={line} />
          </svg>
        )}
        {pin && <span className="place-pin" style={{ left: pin.left, top: pin.top }} />}
      </div>
      <span className="place-credit">© OpenStreetMap</span>
    </div>
  );
}
