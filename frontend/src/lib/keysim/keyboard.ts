import * as THREE from 'three';
import type { Mesh, Scene, WebGLRenderer, PerspectiveCamera, Geometry, Face3 } from 'three';
import layoutData from './config/layout_100.json';
import keymapData from './config/keymap_100.json';
import legendData from './config/cherry.json';
import qmkCodes from './config/qmk_codes.json';
import groupsData from './config/groups.json';

interface KeyDef {
	x: number; y: number; w?: number; h?: number;
}

interface KeyState {
	mesh: Mesh;
	code: string;
	state: number;
}

const GUTTER = 0.08;
const KEY_HEIGHT = 0.5;
const PRESS_DIST = 0.18;
const PRESS_VEL = 0.06;
const RELEASE_VEL = 0.08;
const STATE_IDLE = 0;
const STATE_PRESSING = 1;
const STATE_RELEASING = 2;
const STATE_PRESSED = 3;

const layout = (layoutData as any).layouts.LAYOUT.layout as KeyDef[];
const keymap = (keymapData as any).layers[0] as string[];
const legends = (legendData as any);
const groups = groupsData as any;

function legendChar(code: string): string {
	let ch = legends.chars[code] || '';
	if (legends.encoded && ch.length > 1) {
		ch = String.fromCharCode(parseInt(ch, 16));
	}
	if (code === 'KC_BSPC') {
		let bsiso = legends.chars['KC_BSISO'];
		if (bsiso) {
			ch = legends.encoded ? String.fromCharCode(parseInt(bsiso, 16)) : bsiso;
		}
	}
	return ch;
}

function isMod(code: string): boolean {
	return groups.mods?.includes(code) ?? false;
}

function makeKeyGeometry(w: number, h: number): Geometry {
	const geo = new THREE.BoxGeometry(w, KEY_HEIGHT, h);
	const faces = geo.faces as Face3[];
	for (let i = 0; i < faces.length; i++) {
		faces[i].materialIndex = (i >= 4 && i <= 5) ? 1 : 0;
	}
	return geo;
}

function createLegendTexture(code: string, kw: number, kh: number, bg: string, fg: string): THREE.CanvasTexture {
	const pxPerU = 80;
	const cw = Math.max(pxPerU * kw, 20);
	const ch = Math.max(pxPerU * kh, 20);
	const canvas = document.createElement('canvas');
	canvas.width = cw;
	canvas.height = ch;
	const ctx = canvas.getContext('2d')!;

	ctx.fillStyle = bg;
	ctx.fillRect(0, 0, cw, ch);

	const gradient = ctx.createLinearGradient(0, 0, 0, ch);
	gradient.addColorStop(0, 'rgba(255,255,255,0.1)');
	gradient.addColorStop(0.4, 'rgba(255,255,255,0)');
	gradient.addColorStop(0.6, 'rgba(0,0,0,0)');
	gradient.addColorStop(1, 'rgba(0,0,0,0.15)');
	ctx.fillStyle = gradient;
	ctx.fillRect(0, 0, cw, ch);

	const txt = legendChar(code);
	if (txt) {
		const fontSize = Math.min(pxPerU * 0.5, ch * 0.5);
		ctx.font = `600 ${fontSize}px legends, sans-serif`;
		ctx.textAlign = 'center';
		ctx.textBaseline = 'middle';
		ctx.fillStyle = fg;
		ctx.fillText(txt, cw / 2, ch / 2);
	}

	const tex = new THREE.CanvasTexture(canvas);
	tex.minFilter = THREE.LinearFilter;
	return tex;
}

export interface KeyboardHandle {
	press(eventCode: string): void;
	release(eventCode: string): void;
	destroy(): void;
}

export function initKeyboard(container: HTMLElement, heightPx?: number): KeyboardHandle {
	const keys: KeyState[] = [];

	const w = container.clientWidth || 600;
	const h = heightPx || container.clientHeight || 280;

	const scene: Scene = new THREE.Scene();
	const camera: PerspectiveCamera = new THREE.PerspectiveCamera(48, w / h, 1, 100);
	camera.position.set(0, 10, 14);
	camera.lookAt(0, -2.5, 0);

	const renderer: WebGLRenderer = new THREE.WebGLRenderer({ alpha: true, antialias: true });
	renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
	renderer.setSize(w, h);
	renderer.setClearColor(0x000000, 0);
	container.appendChild(renderer.domElement);

	const ambient = new THREE.AmbientLight(0xffffff, 0.55);
	scene.add(ambient);

	const primary = new THREE.DirectionalLight(0xeeeeee, 0.7);
	primary.position.set(5, 12, 10);
	scene.add(primary);

	const fill = new THREE.DirectionalLight(0xffffff, 0.2);
	fill.position.set(-3, 2, -8);
	scene.add(fill);

	const layoutW = (layoutData as any).width || 22.5;
	const layoutD = (layoutData as any).height || 6.25;

	const caseMat = new THREE.MeshStandardMaterial({
		color: 0x1a1a1a,
		roughness: 0.7,
		metalness: 0.05,
	});
	const caseGeo = new THREE.BoxGeometry(layoutW + 1.4, 0.2, layoutD + 1.0);
	const caseMesh: Mesh = new THREE.Mesh(caseGeo, caseMat);
	caseMesh.position.set(layoutW / 2 - 0.4, -0.1, layoutD / 2 - 0.4);
	scene.add(caseMesh);

	const baseBg = '#2c2c2c';
	const modBg = '#3a3a3a';
	const accentBg = '#c93c3c';
	const fgColor = '#e0e0e0';

	const overrideBg: Record<string, string> = { 'KC_ESC': accentBg };

	const codeMap = new Map<string, KeyState[]>();

	for (let i = 0; i < layout.length && i < keymap.length; i++) {
		const pos = layout[i];
		const code = keymap[i];
		if (!code) continue;

		const kw = (pos.w || 1) - GUTTER;
		const kh = (pos.h || 1) - GUTTER;
		const bg = overrideBg[code] || (isMod(code) ? modBg : baseBg);

		const tex = createLegendTexture(code, kw, kh, bg, fgColor);
		const topMat = new THREE.MeshLambertMaterial({ map: tex });
		const sideMat = new THREE.MeshStandardMaterial({
			color: bg,
			roughness: 0.4,
			metalness: 0.05,
		});

		const geo = makeKeyGeometry(kw, kh);
		const mesh: Mesh = new THREE.Mesh(geo, [sideMat, topMat]);
		mesh.position.set(pos.x + kw / 2, KEY_HEIGHT / 2, pos.y + kh / 2);
		scene.add(mesh);

		const ks: KeyState = { mesh, code, state: STATE_IDLE };
		keys.push(ks);

		let arr = codeMap.get(code);
		if (!arr) { arr = []; codeMap.set(code, arr); }
		arr.push(ks);
	}

	function press(eventCode: string) {
		const qmkCode = (qmkCodes as Record<string, string>)[eventCode];
		if (!qmkCode) return;
		const arr = codeMap.get(qmkCode);
		if (!arr) return;
		for (const k of arr) {
			if (k.state === STATE_IDLE || k.state === STATE_RELEASING) {
				k.state = STATE_PRESSING;
			}
		}
	}

	function release(eventCode: string) {
		const qmkCode = (qmkCodes as Record<string, string>)[eventCode];
		if (!qmkCode) return;
		const arr = codeMap.get(qmkCode);
		if (!arr) return;
		for (const k of arr) {
			if (k.state === STATE_PRESSING || k.state === STATE_PRESSED) {
				k.state = STATE_RELEASING;
			}
		}
	}

	let running = true;
	function animate() {
		if (!running) return;
		requestAnimationFrame(animate);
		for (const k of keys) {
			const y = k.mesh.position.y;
			if (k.state === STATE_PRESSING) {
				if (y <= -PRESS_DIST) {
					k.mesh.position.y = -PRESS_DIST;
					k.state = STATE_PRESSED;
				} else {
					k.mesh.position.y = y - PRESS_VEL;
				}
			} else if (k.state === STATE_RELEASING) {
				if (y >= 0) {
					k.mesh.position.y = 0;
					k.state = STATE_IDLE;
				} else {
					k.mesh.position.y = y + RELEASE_VEL;
				}
			}
		}
		renderer.render(scene, camera);
	}
	animate();

	function destroy() {
		running = false;
		for (const k of keys) {
			scene.remove(k.mesh);
			k.mesh.geometry?.dispose();
			if (Array.isArray(k.mesh.material)) {
				for (const m of k.mesh.material) { m.dispose(); if ((m as any).map) (m as any).map.dispose(); }
			} else {
				k.mesh.material?.dispose();
			}
		}
		renderer.dispose();
	}

	return { press, release, destroy };
}
