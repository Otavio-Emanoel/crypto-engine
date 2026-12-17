import React, { useEffect, useRef } from 'react';

export interface Tilt3DCardProps {
  children: React.ReactNode;
  className?: string;
  style?: React.CSSProperties;
  maxTilt?: number;
  glowColor?: string;
}

export const Tilt3DCard: React.FC<Tilt3DCardProps> = ({
  children,
  className,
  style,
  maxTilt = 8,
  glowColor = 'rgba(34, 211, 238, 0.16)',
}) => {
  const cardRef = useRef<HTMLDivElement | null>(null);
  const sheenRef = useRef<HTMLDivElement | null>(null);
  const rafRef = useRef<number>(0);
  const reducedMotionRef = useRef<boolean>(false);

  useEffect(() => {
    const motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)');
    reducedMotionRef.current = motionQuery.matches;

    const handleMotionChange = (e: MediaQueryListEvent) => {
      reducedMotionRef.current = e.matches;
      if (e.matches && cardRef.current) {
        cardRef.current.style.transform = 'perspective(1100px) rotateX(0deg) rotateY(0deg) translateZ(0px)';
      }
    };

    motionQuery.addEventListener('change', handleMotionChange);
    return () => {
      motionQuery.removeEventListener('change', handleMotionChange);
      if (rafRef.current) {
        window.cancelAnimationFrame(rafRef.current);
      }
    };
  }, []);

  const handlePointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const card = cardRef.current;
    if (!card) return;

    const rect = card.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;

    const px = Math.min(Math.max((e.clientX - rect.left) / rect.width, 0), 1);
    const py = Math.min(Math.max((e.clientY - rect.top) / rect.height, 0), 1);

    if (rafRef.current) {
      window.cancelAnimationFrame(rafRef.current);
    }

    rafRef.current = window.requestAnimationFrame(() => {
      const mx = `${(px * 100).toFixed(2)}%`;
      const my = `${(py * 100).toFixed(2)}%`;
      card.style.setProperty('--mx', mx);
      card.style.setProperty('--my', my);

      if (sheenRef.current) {
        sheenRef.current.style.opacity = '1';
      }

      if (!reducedMotionRef.current) {
        const rotateY = (px - 0.5) * 2 * maxTilt;
        const rotateX = (0.5 - py) * 2 * maxTilt;
        card.style.transition = 'transform 90ms cubic-bezier(0.22, 1, 0.36, 1)';
        card.style.transform = `perspective(1100px) rotateX(${rotateX.toFixed(2)}deg) rotateY(${rotateY.toFixed(2)}deg) translateZ(8px)`;
      }
    });
  };

  const handlePointerLeave = () => {
    const card = cardRef.current;
    if (!card) return;

    if (rafRef.current) {
      window.cancelAnimationFrame(rafRef.current);
      rafRef.current = 0;
    }

    card.style.transition = 'transform 420ms cubic-bezier(0.22, 1, 0.36, 1)';
    card.style.transform = 'perspective(1100px) rotateX(0deg) rotateY(0deg) translateZ(0px)';
    card.style.setProperty('--mx', '50%');
    card.style.setProperty('--my', '50%');

    if (sheenRef.current) {
      sheenRef.current.style.opacity = '0';
    }
  };

  return (
    <div
      ref={cardRef}
      className={className}
      onPointerMove={handlePointerMove}
      onPointerLeave={handlePointerLeave}
      style={{
        position: 'relative',
        transformStyle: 'preserve-3d',
        willChange: 'transform',
        ['--mx' as string]: '50%',
        ['--my' as string]: '50%',
        ...style,
      }}
    >
      <div
        ref={sheenRef}
        aria-hidden="true"
        style={{
          position: 'absolute',
          inset: 0,
          borderRadius: 'inherit',
          pointerEvents: 'none',
          opacity: 0,
          transition: 'opacity 260ms ease',
          background: `radial-gradient(420px circle at var(--mx, 50%) var(--my, 50%), ${glowColor}, transparent 68%)`,
          zIndex: 1,
        }}
      />
      <div style={{ position: 'relative', zIndex: 2, height: '100%' }}>
        {children}
      </div>
    </div>
  );
};
