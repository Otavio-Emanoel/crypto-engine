import React, { useEffect, useRef } from 'react';
import * as THREE from 'three';

export interface Scene3DProps {
  intensity?: number;
}

const STAR_COUNT = 1400;

export const Scene3D: React.FC<Scene3DProps> = ({ intensity = 1 }) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const intensityRef = useRef<number>(intensity);

  useEffect(() => {
    intensityRef.current = intensity;
  }, [intensity]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;

    const motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)');
    let reducedMotion = motionQuery.matches;

    const scene = new THREE.Scene();
    scene.background = new THREE.Color(0x040711);
    scene.fog = new THREE.FogExp2(0x040711, 0.045);

    const camera = new THREE.PerspectiveCamera(
      55,
      window.innerWidth / Math.max(window.innerHeight, 1),
      0.1,
      100
    );
    camera.position.set(0, 0.25, 7.2);

    const renderer = new THREE.WebGLRenderer({
      canvas,
      antialias: true,
      alpha: false,
      powerPreference: 'high-performance',
    });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setSize(window.innerWidth, window.innerHeight, false);
    renderer.toneMapping = THREE.ACESFilmicToneMapping;
    renderer.toneMappingExposure = 1.1;

    // Lighting for the physical/iridescent core
    const ambientLight = new THREE.AmbientLight(0x1e293b, 1.4);
    scene.add(ambientLight);

    const cyanLight = new THREE.PointLight(0x22d3ee, 18, 22, 1.6);
    cyanLight.position.set(3.5, 2.5, 3.5);
    scene.add(cyanLight);

    const violetLight = new THREE.PointLight(0x8b5cf6, 16, 22, 1.6);
    violetLight.position.set(-3.5, -2.5, 3.0);
    scene.add(violetLight);

    const emeraldLight = new THREE.PointLight(0x10b981, 8, 18, 1.8);
    emeraldLight.position.set(0, 3.5, -3.0);
    scene.add(emeraldLight);

    // Central crystal + orbital rings group
    const coreGroup = new THREE.Group();
    scene.add(coreGroup);

    const coreGeo = new THREE.IcosahedronGeometry(1.32, 1);
    const coreMat = new THREE.MeshPhysicalMaterial({
      color: 0x09152a,
      emissive: 0x0e3a5c,
      emissiveIntensity: 0.45,
      metalness: 0.25,
      roughness: 0.14,
      iridescence: 1.0,
      iridescenceIOR: 1.65,
      clearcoat: 0.9,
      clearcoatRoughness: 0.1,
      transparent: true,
      opacity: 0.88,
    });
    const coreMesh = new THREE.Mesh(coreGeo, coreMat);
    coreGroup.add(coreMesh);

    const wireGeo = new THREE.IcosahedronGeometry(1.5, 1);
    const wireMat = new THREE.MeshBasicMaterial({
      color: 0x22d3ee,
      wireframe: true,
      transparent: true,
      opacity: 0.34,
    });
    const wireMesh = new THREE.Mesh(wireGeo, wireMat);
    coreGroup.add(wireMesh);

    // Two counter-rotating orbital torus rings
    const ringCyanGeo = new THREE.TorusGeometry(2.35, 0.018, 16, 128);
    const ringCyanMat = new THREE.MeshBasicMaterial({
      color: 0x22d3ee,
      transparent: true,
      opacity: 0.65,
    });
    const ringCyan = new THREE.Mesh(ringCyanGeo, ringCyanMat);
    ringCyan.rotation.set(Math.PI * 0.38, 0.28, 0);
    coreGroup.add(ringCyan);

    const ringVioletGeo = new THREE.TorusGeometry(2.95, 0.015, 16, 128);
    const ringVioletMat = new THREE.MeshBasicMaterial({
      color: 0x8b5cf6,
      transparent: true,
      opacity: 0.55,
    });
    const ringViolet = new THREE.Mesh(ringVioletGeo, ringVioletMat);
    ringViolet.rotation.set(-Math.PI * 0.32, -0.45, 0.2);
    coreGroup.add(ringViolet);

    // 1,400-particle 3D starfield (cyan, violet, emerald)
    const starPositions = new Float32Array(STAR_COUNT * 3);
    const starColors = new Float32Array(STAR_COUNT * 3);
    const palette = [
      new THREE.Color(0x22d3ee),
      new THREE.Color(0x8b5cf6),
      new THREE.Color(0x10b981),
    ];

    for (let i = 0; i < STAR_COUNT; i++) {
      const i3 = i * 3;
      const radius = 5.5 + Math.random() * 28;
      const theta = Math.random() * Math.PI * 2;
      const phi = Math.acos(2 * Math.random() - 1);

      starPositions[i3] = radius * Math.sin(phi) * Math.cos(theta);
      starPositions[i3 + 1] = radius * Math.sin(phi) * Math.sin(theta);
      starPositions[i3 + 2] = radius * Math.cos(phi);

      const baseColor = palette[i % palette.length];
      const brightness = 0.65 + Math.random() * 0.35;
      starColors[i3] = baseColor.r * brightness;
      starColors[i3 + 1] = baseColor.g * brightness;
      starColors[i3 + 2] = baseColor.b * brightness;
    }

    const starGeo = new THREE.BufferGeometry();
    starGeo.setAttribute('position', new THREE.BufferAttribute(starPositions, 3));
    starGeo.setAttribute('color', new THREE.BufferAttribute(starColors, 3));

    const starMat = new THREE.PointsMaterial({
      size: 0.08,
      vertexColors: true,
      transparent: true,
      opacity: 0.85,
      sizeAttenuation: true,
      depthWrite: false,
      blending: THREE.AdditiveBlending,
    });

    const starField = new THREE.Points(starGeo, starMat);
    scene.add(starField);

    // Pointer parallax targets
    const pointerTarget = { x: 0, y: 0 };
    const pointerCurrent = { x: 0, y: 0 };

    const handlePointerMove = (e: PointerEvent) => {
      if (reducedMotion) return;
      const nx = (e.clientX / Math.max(window.innerWidth, 1)) * 2 - 1;
      const ny = (e.clientY / Math.max(window.innerHeight, 1)) * 2 - 1;
      pointerTarget.x = nx;
      pointerTarget.y = ny;
    };

    const handleResize = () => {
      const width = window.innerWidth;
      const height = Math.max(window.innerHeight, 1);
      camera.aspect = width / height;
      camera.updateProjectionMatrix();
      renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
      renderer.setSize(width, height, false);
      if (reducedMotion) {
        renderer.render(scene, camera);
      }
    };

    let rafId = 0;
    let lastTime = performance.now();

    const renderFrame = (now: number) => {
      const dt = Math.min((now - lastTime) / 1000, 0.1);
      lastTime = now;

      const scale = Math.max(0.1, intensityRef.current);

      if (!reducedMotion) {
        coreMesh.rotation.y += dt * 0.24 * scale;
        coreMesh.rotation.x += dt * 0.12 * scale;
        wireMesh.rotation.y -= dt * 0.16 * scale;
        wireMesh.rotation.z += dt * 0.09 * scale;

        ringCyan.rotation.z += dt * 0.42 * scale;
        ringViolet.rotation.z -= dt * 0.34 * scale;

        starField.rotation.y += dt * 0.025 * scale;
        starField.rotation.x += dt * 0.008 * scale;

        const lerpFactor = 1 - Math.exp(-4.5 * dt);
        pointerCurrent.x += (pointerTarget.x - pointerCurrent.x) * lerpFactor;
        pointerCurrent.y += (pointerTarget.y - pointerCurrent.y) * lerpFactor;

        camera.position.x = pointerCurrent.x * 0.65 * Math.min(scale, 1.5);
        camera.position.y = 0.25 - pointerCurrent.y * 0.45 * Math.min(scale, 1.5);
        camera.lookAt(0, 0, 0);

        coreGroup.rotation.x = -pointerCurrent.y * 0.14;
        coreGroup.rotation.y = pointerCurrent.x * 0.18;
      }

      renderer.render(scene, camera);

      if (!reducedMotion) {
        rafId = window.requestAnimationFrame(renderFrame);
      }
    };

    const handleMotionChange = (e: MediaQueryListEvent) => {
      reducedMotion = e.matches;
      if (reducedMotion) {
        window.cancelAnimationFrame(rafId);
        rafId = 0;
        pointerTarget.x = 0;
        pointerTarget.y = 0;
        pointerCurrent.x = 0;
        pointerCurrent.y = 0;
        camera.position.set(0, 0.25, 7.2);
        camera.lookAt(0, 0, 0);
        coreGroup.rotation.set(0, 0, 0);
        renderer.render(scene, camera);
      } else {
        lastTime = performance.now();
        rafId = window.requestAnimationFrame(renderFrame);
      }
    };

    window.addEventListener('pointermove', handlePointerMove, { passive: true });
    window.addEventListener('resize', handleResize);
    motionQuery.addEventListener('change', handleMotionChange);

    if (reducedMotion) {
      renderer.render(scene, camera);
    } else {
      rafId = window.requestAnimationFrame(renderFrame);
    }

    return () => {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener('pointermove', handlePointerMove);
      window.removeEventListener('resize', handleResize);
      motionQuery.removeEventListener('change', handleMotionChange);

      coreGeo.dispose();
      coreMat.dispose();
      wireGeo.dispose();
      wireMat.dispose();
      ringCyanGeo.dispose();
      ringCyanMat.dispose();
      ringVioletGeo.dispose();
      ringVioletMat.dispose();
      starGeo.dispose();
      starMat.dispose();
      renderer.dispose();
    };
  }, []);

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      style={{
        position: 'fixed',
        inset: 0,
        zIndex: 0,
        pointerEvents: 'none',
        width: '100%',
        height: '100%',
        display: 'block',
      }}
    />
  );
};
