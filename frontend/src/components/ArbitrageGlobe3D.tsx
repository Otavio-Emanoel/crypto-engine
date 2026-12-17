import React, { useEffect, useMemo, useRef, useState } from 'react';
import * as THREE from 'three';
import type { Opportunity } from '../types';

export interface ArbitrageGlobe3DProps {
  opportunities: Opportunity[];
  activeSymbol?: string;
}

interface ExchangeNodeDef {
  key: string;
  label: string;
  color: number;
  hex: string;
  latDeg: number;
  lonDeg: number;
}

const GLOBE_RADIUS = 1.75;
const NODE_RADIUS = 1.79;
const MAX_ARCS = 14;

const EXCHANGE_NODES: ExchangeNodeDef[] = [
  { key: 'kucoin', label: 'KuCoin', color: 0x10b981, hex: '#10b981', latDeg: 28, lonDeg: -75 },
  { key: 'gateio', label: 'Gate.io', color: 0x22d3ee, hex: '#22d3ee', latDeg: 34, lonDeg: 18 },
  { key: 'mexc', label: 'MEXC', color: 0x38bdf8, hex: '#38bdf8', latDeg: 18, lonDeg: 112 },
  { key: 'bitget', label: 'Bitget', color: 0x06b6d4, hex: '#06b6d4', latDeg: -26, lonDeg: 62 },
  { key: 'bingx', label: 'BingX', color: 0x8b5cf6, hex: '#8b5cf6', latDeg: -22, lonDeg: -145 },
];

function normalizeExchange(name: string): string {
  return name.toLowerCase().replace(/[^a-z0-9]/g, '');
}

function latLonToVec3(latDeg: number, lonDeg: number, radius: number): THREE.Vector3 {
  const phi = THREE.MathUtils.degToRad(90 - latDeg);
  const theta = THREE.MathUtils.degToRad(lonDeg + 180);
  return new THREE.Vector3(
    -radius * Math.sin(phi) * Math.cos(theta),
    radius * Math.cos(phi),
    radius * Math.sin(phi) * Math.sin(theta)
  );
}

interface ArcData {
  curve: THREE.QuadraticBezierCurve3;
  color: number;
  speed: number;
  phase: number;
}

export const ArbitrageGlobe3D: React.FC<ArbitrageGlobe3DProps> = ({
  opportunities,
  activeSymbol,
}) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const labelRefs = useRef<Record<string, HTMLDivElement | null>>({});
  const arcsGroupRef = useRef<THREE.Group | null>(null);
  const arcResourcesRef = useRef<{
    geometries: THREE.BufferGeometry[];
    materials: THREE.Material[];
    pulses: { mesh: THREE.Mesh; curve: THREE.QuadraticBezierCurve3; speed: number; phase: number }[];
  }>({ geometries: [], materials: [], pulses: [] });
  const renderOnceRef = useRef<(() => void) | null>(null);

  const [isDragging, setIsDragging] = useState(false);

  // Filter and rank top opportunities for arc rendering
  const visibleOpportunities = useMemo(() => {
    const normalizedSymbol = activeSymbol?.trim().toUpperCase();
    const symbolMatches = normalizedSymbol
      ? opportunities.filter((o) => o.symbol.toUpperCase() === normalizedSymbol)
      : [];

    const source = symbolMatches.length > 0 ? symbolMatches : opportunities;
    return [...source]
      .sort((a, b) => Math.abs(b.entrySpread) - Math.abs(a.entrySpread))
      .slice(0, MAX_ARCS);
  }, [opportunities, activeSymbol]);

  const activeRouteCount = useMemo(() => {
    const validKeys = new Set(EXCHANGE_NODES.map((n) => n.key));
    let count = 0;
    for (const opp of visibleOpportunities) {
      const from = normalizeExchange(opp.buyFrom);
      const to = normalizeExchange(opp.sellTo);
      if (validKeys.has(from) && validKeys.has(to) && from !== to) {
        count++;
      }
    }
    return count;
  }, [visibleOpportunities]);

  // Initialize Three.js scene, sphere, nodes, drag-to-orbit, and cleanup
  useEffect(() => {
    const container = containerRef.current;
    const canvas = canvasRef.current;
    if (!container || !canvas) return;

    const motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)');
    let reducedMotion = motionQuery.matches;

    const width = Math.max(container.clientWidth, 1);
    const height = Math.max(container.clientHeight, 1);

    const scene = new THREE.Scene();

    const camera = new THREE.PerspectiveCamera(42, width / height, 0.1, 50);
    camera.position.set(0, 0.35, 5.25);
    camera.lookAt(0, 0, 0);

    const renderer = new THREE.WebGLRenderer({
      canvas,
      antialias: true,
      alpha: true,
      powerPreference: 'high-performance',
    });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setSize(width, height, false);

    const globeGroup = new THREE.Group();
    globeGroup.rotation.set(0.18, -0.4, 0);
    scene.add(globeGroup);

    // Wireframe sphere + subtle inner occluder sphere
    const wireGeo = new THREE.SphereGeometry(GLOBE_RADIUS, 24, 18);
    const wireMat = new THREE.MeshBasicMaterial({
      color: 0x1e3a5f,
      wireframe: true,
      transparent: true,
      opacity: 0.32,
    });
    const wireSphere = new THREE.Mesh(wireGeo, wireMat);
    globeGroup.add(wireSphere);

    const innerGeo = new THREE.SphereGeometry(GLOBE_RADIUS * 0.985, 24, 18);
    const innerMat = new THREE.MeshBasicMaterial({
      color: 0x050a14,
      transparent: true,
      opacity: 0.62,
    });
    const innerSphere = new THREE.Mesh(innerGeo, innerMat);
    globeGroup.add(innerSphere);

    // Equatorial accent ring
    const eqGeo = new THREE.TorusGeometry(GLOBE_RADIUS * 1.04, 0.008, 8, 96);
    const eqMat = new THREE.MeshBasicMaterial({
      color: 0x22d3ee,
      transparent: true,
      opacity: 0.22,
    });
    const eqRing = new THREE.Mesh(eqGeo, eqMat);
    eqRing.rotation.x = Math.PI / 2;
    globeGroup.add(eqRing);

    // Exchange nodes
    const nodeGeo = new THREE.SphereGeometry(0.082, 16, 16);
    const haloGeo = new THREE.SphereGeometry(0.155, 16, 16);
    const nodeMaterials: THREE.Material[] = [];
    const nodeLocalPositions: Record<string, THREE.Vector3> = {};
    const nodeMeshes: Record<string, THREE.Mesh> = {};

    for (const node of EXCHANGE_NODES) {
      const pos = latLonToVec3(node.latDeg, node.lonDeg, NODE_RADIUS);
      nodeLocalPositions[node.key] = pos;

      const mat = new THREE.MeshBasicMaterial({ color: node.color });
      nodeMaterials.push(mat);
      const mesh = new THREE.Mesh(nodeGeo, mat);
      mesh.position.copy(pos);
      globeGroup.add(mesh);
      nodeMeshes[node.key] = mesh;

      const haloMat = new THREE.MeshBasicMaterial({
        color: node.color,
        transparent: true,
        opacity: 0.25,
        blending: THREE.AdditiveBlending,
        depthWrite: false,
      });
      nodeMaterials.push(haloMat);
      const halo = new THREE.Mesh(haloGeo, haloMat);
      halo.position.copy(pos);
      globeGroup.add(halo);
    }

    // Group for dynamic arbitrage arcs & pulse particles
    const arcsGroup = new THREE.Group();
    globeGroup.add(arcsGroup);
    arcsGroupRef.current = arcsGroup;

    // Drag & inertia state
    let dragging = false;
    let activePointerId: number | null = null;
    let lastX = 0;
    let lastY = 0;
    let velX = 0;
    let velY = 0;

    const projVec = new THREE.Vector3();
    const camDir = new THREE.Vector3();

    const updateHudLabels = () => {
      const w = container.clientWidth;
      const h = container.clientHeight;
      if (w <= 0 || h <= 0) return;

      for (const node of EXCHANGE_NODES) {
        const el = labelRefs.current[node.key];
        const mesh = nodeMeshes[node.key];
        if (!el || !mesh) continue;

        mesh.getWorldPosition(projVec);
        camDir.copy(projVec).sub(camera.position).normalize();
        const facing = projVec.clone().normalize().dot(camDir) < 0.15;

        projVec.project(camera);
        const x = (projVec.x * 0.5 + 0.5) * w;
        const y = (-projVec.y * 0.5 + 0.5) * h;

        el.style.transform = `translate3d(${x.toFixed(1)}px, ${y.toFixed(1)}px, 0) translate(-50%, -135%)`;
        el.style.opacity = facing ? '0.96' : '0.32';
      }
    };

    const handlePointerDown = (e: PointerEvent) => {
      dragging = true;
      activePointerId = e.pointerId;
      lastX = e.clientX;
      lastY = e.clientY;
      velX = 0;
      velY = 0;
      setIsDragging(true);
      container.setPointerCapture(e.pointerId);
    };

    const handlePointerMove = (e: PointerEvent) => {
      if (!dragging || e.pointerId !== activePointerId) return;
      const dx = e.clientX - lastX;
      const dy = e.clientY - lastY;
      lastX = e.clientX;
      lastY = e.clientY;

      const sensitivity = 0.0065;
      velY = dx * sensitivity;
      velX = dy * sensitivity;

      globeGroup.rotation.y += velY;
      globeGroup.rotation.x = THREE.MathUtils.clamp(
        globeGroup.rotation.x + velX,
        -1.05,
        1.05
      );

      if (reducedMotion) {
        updateHudLabels();
        renderer.render(scene, camera);
      }
    };

    const stopDragging = (e: PointerEvent) => {
      if (!dragging || e.pointerId !== activePointerId) return;
      dragging = false;
      activePointerId = null;
      setIsDragging(false);
      if (container.hasPointerCapture(e.pointerId)) {
        container.releasePointerCapture(e.pointerId);
      }
    };

    container.addEventListener('pointerdown', handlePointerDown);
    container.addEventListener('pointermove', handlePointerMove);
    container.addEventListener('pointerup', stopDragging);
    container.addEventListener('pointercancel', stopDragging);

    const resizeObserver = new ResizeObserver(() => {
      const w = Math.max(container.clientWidth, 1);
      const h = Math.max(container.clientHeight, 1);
      camera.aspect = w / h;
      camera.updateProjectionMatrix();
      renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
      renderer.setSize(w, h, false);
      updateHudLabels();
      renderer.render(scene, camera);
    });
    resizeObserver.observe(container);

    let rafId = 0;
    let lastTime = performance.now();
    let elapsed = 0;

    const renderFrame = (now: number) => {
      const dt = Math.min((now - lastTime) / 1000, 0.1);
      lastTime = now;
      elapsed += dt;

      if (!reducedMotion) {
        if (!dragging) {
          // Smooth inertia decay + gentle auto-orbit
          velX *= Math.exp(-5 * dt);
          velY *= Math.exp(-5 * dt);
          globeGroup.rotation.y += velY + dt * 0.22;
          globeGroup.rotation.x = THREE.MathUtils.clamp(
            globeGroup.rotation.x + velX,
            -1.05,
            1.05
          );
        }

        // Animate pulse particles along each Bezier arc
        for (const pulse of arcResourcesRef.current.pulses) {
          const t = (elapsed * pulse.speed + pulse.phase) % 1;
          pulse.curve.getPoint(t, pulse.mesh.position);
        }
      }

      globeGroup.updateMatrixWorld();
      updateHudLabels();
      renderer.render(scene, camera);

      if (!reducedMotion) {
        rafId = window.requestAnimationFrame(renderFrame);
      }
    };

    renderOnceRef.current = () => {
      globeGroup.updateMatrixWorld();
      updateHudLabels();
      renderer.render(scene, camera);
    };

    const handleMotionChange = (e: MediaQueryListEvent) => {
      reducedMotion = e.matches;
      if (reducedMotion) {
        window.cancelAnimationFrame(rafId);
        rafId = 0;
        renderOnceRef.current?.();
      } else {
        lastTime = performance.now();
        rafId = window.requestAnimationFrame(renderFrame);
      }
    };
    motionQuery.addEventListener('change', handleMotionChange);

    if (reducedMotion) {
      renderOnceRef.current();
    } else {
      rafId = window.requestAnimationFrame(renderFrame);
    }

    return () => {
      window.cancelAnimationFrame(rafId);
      renderOnceRef.current = null;
      arcsGroupRef.current = null;

      container.removeEventListener('pointerdown', handlePointerDown);
      container.removeEventListener('pointermove', handlePointerMove);
      container.removeEventListener('pointerup', stopDragging);
      container.removeEventListener('pointercancel', stopDragging);
      resizeObserver.disconnect();
      motionQuery.removeEventListener('change', handleMotionChange);

      // Dispose dynamic arc resources
      for (const geo of arcResourcesRef.current.geometries) geo.dispose();
      for (const mat of arcResourcesRef.current.materials) mat.dispose();
      arcResourcesRef.current = { geometries: [], materials: [], pulses: [] };

      // Dispose static resources
      wireGeo.dispose();
      wireMat.dispose();
      innerGeo.dispose();
      innerMat.dispose();
      eqGeo.dispose();
      eqMat.dispose();
      nodeGeo.dispose();
      haloGeo.dispose();
      for (const mat of nodeMaterials) mat.dispose();
      renderer.dispose();
    };
  }, []);

  // Rebuild curved QuadraticBezierCurve3 arbitrage arcs when opportunities change
  useEffect(() => {
    const arcsGroup = arcsGroupRef.current;
    if (!arcsGroup) return;

    // Clear & dispose previous arcs
    while (arcsGroup.children.length > 0) {
      arcsGroup.remove(arcsGroup.children[0]);
    }
    for (const geo of arcResourcesRef.current.geometries) geo.dispose();
    for (const mat of arcResourcesRef.current.materials) mat.dispose();
    arcResourcesRef.current = { geometries: [], materials: [], pulses: [] };

    const posByExchange = new Map<string, THREE.Vector3>();
    for (const node of EXCHANGE_NODES) {
      posByExchange.set(node.key, latLonToVec3(node.latDeg, node.lonDeg, NODE_RADIUS));
    }

    const arcList: ArcData[] = [];
    for (let i = 0; i < visibleOpportunities.length; i++) {
      const opp = visibleOpportunities[i];
      const start = posByExchange.get(normalizeExchange(opp.buyFrom));
      const end = posByExchange.get(normalizeExchange(opp.sellTo));
      if (!start || !end || start.equals(end)) continue;

      const dist = start.distanceTo(end);
      const midHeight = NODE_RADIUS + 0.42 + Math.min(dist * 0.22, 0.72) + (i % 3) * 0.05;
      const mid = start.clone().add(end).multiplyScalar(0.5).normalize().multiplyScalar(midHeight);
      const curve = new THREE.QuadraticBezierCurve3(start, mid, end);

      const isFutures = opp.type === 'SPOT_FUTURE' || opp.type === 'FUTURE_FUTURE';
      const color = isFutures
        ? 0x8b5cf6
        : opp.entrySpread >= 0.5
          ? 0x10b981
          : 0x22d3ee;

      arcList.push({
        curve,
        color,
        speed: 0.38 + (i % 4) * 0.08,
        phase: (i * 0.23) % 1,
      });
    }

    if (arcList.length > 0) {
      const pulseGeo = new THREE.SphereGeometry(0.036, 10, 10);
      arcResourcesRef.current.geometries.push(pulseGeo);

      for (const arc of arcList) {
        const tubeGeo = new THREE.TubeGeometry(arc.curve, 32, 0.012, 6, false);
        const tubeMat = new THREE.MeshBasicMaterial({
          color: arc.color,
          transparent: true,
          opacity: 0.78,
          blending: THREE.AdditiveBlending,
          depthWrite: false,
        });
        const tubeMesh = new THREE.Mesh(tubeGeo, tubeMat);
        arcsGroup.add(tubeMesh);

        const pulseMat = new THREE.MeshBasicMaterial({
          color: arc.color,
          transparent: true,
          opacity: 0.95,
          blending: THREE.AdditiveBlending,
          depthWrite: false,
        });
        const pulseMesh = new THREE.Mesh(pulseGeo, pulseMat);
        arc.curve.getPoint(arc.phase, pulseMesh.position);
        arcsGroup.add(pulseMesh);

        arcResourcesRef.current.geometries.push(tubeGeo);
        arcResourcesRef.current.materials.push(tubeMat, pulseMat);
        arcResourcesRef.current.pulses.push({
          mesh: pulseMesh,
          curve: arc.curve,
          speed: arc.speed,
          phase: arc.phase,
        });
      }
    }

    renderOnceRef.current?.();
  }, [visibleOpportunities]);

  return (
    <div
      ref={containerRef}
      style={{
        position: 'relative',
        width: '100%',
        height: '260px',
        cursor: isDragging ? 'grabbing' : 'grab',
        touchAction: 'none',
        userSelect: 'none',
        overflow: 'hidden',
        borderRadius: '12px',
        background:
          'radial-gradient(circle at 50% 45%, rgba(34, 211, 238, 0.08), rgba(6, 11, 22, 0.92) 72%)',
        border: '1px solid rgba(36, 48, 71, 0.85)',
      }}
    >
      <canvas
        ref={canvasRef}
        style={{
          width: '100%',
          height: '100%',
          display: 'block',
        }}
      />

      {/* Projected 3D Exchange Node Labels */}
      <div
        aria-hidden="true"
        style={{
          position: 'absolute',
          inset: 0,
          pointerEvents: 'none',
          overflow: 'hidden',
        }}
      >
        {EXCHANGE_NODES.map((node) => (
          <div
            key={node.key}
            ref={(el) => {
              labelRefs.current[node.key] = el;
            }}
            style={{
              position: 'absolute',
              top: 0,
              left: 0,
              padding: '2px 7px',
              borderRadius: '999px',
              fontSize: '10px',
              fontWeight: 600,
              letterSpacing: '0.02em',
              color: '#e6edf7',
              background: 'rgba(8, 13, 24, 0.82)',
              border: `1px solid ${node.hex}66`,
              boxShadow: `0 0 10px ${node.hex}33`,
              whiteSpace: 'nowrap',
              transition: 'opacity 120ms linear',
              willChange: 'transform, opacity',
            }}
          >
            <span
              style={{
                display: 'inline-block',
                width: '6px',
                height: '6px',
                borderRadius: '50%',
                background: node.hex,
                marginRight: '5px',
                verticalAlign: 'middle',
              }}
            />
            {node.label}
          </div>
        ))}
      </div>

      {/* Crisp Top-Left & Bottom-Right HUD Overlay */}
      <div
        style={{
          position: 'absolute',
          top: '10px',
          left: '12px',
          right: '12px',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          pointerEvents: 'none',
          gap: '8px',
        }}
      >
        <div
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: '6px',
            padding: '4px 9px',
            borderRadius: '999px',
            background: 'rgba(8, 13, 24, 0.78)',
            border: '1px solid rgba(34, 211, 238, 0.25)',
            fontSize: '11px',
            fontWeight: 600,
            color: '#e6edf7',
            backdropFilter: 'blur(6px)',
          }}
        >
          <span
            style={{
              width: '7px',
              height: '7px',
              borderRadius: '50%',
              background: activeRouteCount > 0 ? '#10b981' : '#22d3ee',
              boxShadow: activeRouteCount > 0 ? '0 0 8px #10b981' : '0 0 8px #22d3ee',
            }}
          />
          <span>
            {activeRouteCount} active {activeRouteCount === 1 ? 'cross' : 'crosses'}
          </span>
          {activeSymbol ? (
            <span style={{ color: '#22d3ee', marginLeft: '2px' }}>· {activeSymbol}</span>
          ) : null}
        </div>

        <div
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: '8px',
            padding: '4px 9px',
            borderRadius: '999px',
            background: 'rgba(8, 13, 24, 0.72)',
            border: '1px solid rgba(36, 48, 71, 0.8)',
            fontSize: '10px',
            color: '#8b9bb4',
          }}
        >
          <span style={{ color: '#10b981' }}>● Spot</span>
          <span style={{ color: '#8b5cf6' }}>● Futures</span>
        </div>
      </div>

      <div
        style={{
          position: 'absolute',
          bottom: '10px',
          right: '12px',
          padding: '3px 8px',
          borderRadius: '6px',
          background: 'rgba(8, 13, 24, 0.74)',
          border: '1px solid rgba(36, 48, 71, 0.75)',
          fontSize: '10px',
          color: '#8b9bb4',
          pointerEvents: 'none',
          letterSpacing: '0.01em',
        }}
      >
        Drag to orbit 3D topology
      </div>
    </div>
  );
};
