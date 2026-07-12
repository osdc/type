import * as THREE from 'three';
import layoutData from './config/layout_100.json';
import keymapData from './config/keymap_100.json';
import legends from './config/cherry.json';
import qmkCodes from './config/qmk_codes.json';
import groups from './config/groups.json';
import modernDolch from './config/modern_dolch.json';
import albedoUrl from './assets/brushed-metal_albedo-512.png';
import roughnessUrl from './assets/brushed-metal_roughness-512.png';
import aoUrl from './assets/brushed-metal_ao-512.png';
import keyShadowUrl from './assets/shadow-key-noise.png';
import boardShadowUrl from './assets/shadow-100.png';
import legendsFontUrl from './assets/legends.ttf';

interface KeyDef { x: number; y: number; w?: number; h?: number; row?: number }
interface KeyState { mesh: THREE.Mesh; code: string; state: number; w: number; h: number; background: string; foreground: string; timer?: number }

export interface KeyboardHandle {
	press(eventCode: string): void;
	release(eventCode: string): void;
	highlight(eventCode: string, durationMs?: number): void;
	destroy(): void;
}

const layout = (layoutData as { layouts: { LAYOUT: { layout: KeyDef[] } }; width: number; height: number }).layouts.LAYOUT.layout;
const keymap = (keymapData as { layers: string[][] }).layers[0];
const legendChars = (legends as { chars: Record<string, string> }).chars;
const mods = new Set((groups as { mods: string[] }).mods);
const colorway = (modernDolch as { swatches: Record<string, { background: string; color: string }> }).swatches;
const overrides = (modernDolch as { override: Record<string, keyof typeof colorway> }).override;
const INITIAL = 0;
const PRESSED = 1;
const UP = 2;
const DOWN = 3;

function capGeometry(w: number, h: number, row: number): THREE.Geometry {
	const gutter = 0.05;
	const corner = 0.05;
	const inset = 0.15;
	const topInset = 0.05;
	const width = w - gutter;
	const depth = h - gutter;
	const geometry = new THREE.Geometry();
	geometry.vertices.push(
		new THREE.Vector3(0, 0, 0), new THREE.Vector3(width, 0, 0), new THREE.Vector3(width, 0, depth), new THREE.Vector3(0, 0, depth),
		new THREE.Vector3(inset, 0.5, topInset + corner), new THREE.Vector3(inset + corner, 0.5, topInset),
		new THREE.Vector3(width - inset - corner, 0.5, topInset), new THREE.Vector3(width - inset, 0.5, topInset + corner),
		new THREE.Vector3(width - inset, 0.5, depth - inset - corner), new THREE.Vector3(width - inset - corner, 0.5, depth - inset),
		new THREE.Vector3(inset + corner, 0.5, depth - inset), new THREE.Vector3(inset, 0.5, depth - inset - corner)
	);
	const faces = [[4, 7, 5], [7, 6, 5], [9, 11, 10], [9, 8, 11], [4, 11, 7], [8, 7, 11], [0, 4, 5], [1, 6, 7], [2, 8, 9], [3, 10, 11], [0, 5, 1], [1, 5, 6], [2, 7, 8], [2, 1, 7], [0, 3, 11], [0, 11, 4], [3, 2, 9], [3, 9, 10]];
	faces.forEach(([a, b, c], index) => geometry.faces.push(new THREE.Face3(a, b, c, undefined, undefined, index < 6 ? 3 : 2)));
	geometry.faceVertexUvs[0].push(
		[new THREE.Vector2(0, 1 - corner), new THREE.Vector2(1, 1 - corner), new THREE.Vector2(corner, 1)],
		[new THREE.Vector2(1, 1 - corner), new THREE.Vector2(1 - corner, 1), new THREE.Vector2(corner, 1)],
		[new THREE.Vector2(1 - corner, 0), new THREE.Vector2(0, corner), new THREE.Vector2(corner, 0)],
		[new THREE.Vector2(1 - corner, 0), new THREE.Vector2(1, corner), new THREE.Vector2(0, corner)],
		[new THREE.Vector2(0, 1 - corner), new THREE.Vector2(0, corner), new THREE.Vector2(1, 1 - corner)],
		[new THREE.Vector2(1, corner), new THREE.Vector2(1, 1 - corner), new THREE.Vector2(0, corner)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(0, 0), new THREE.Vector2(0, 0)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(0, 0), new THREE.Vector2(0, 0)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(0, 0), new THREE.Vector2(0, 0)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(0, 0), new THREE.Vector2(0, 0)],
		[new THREE.Vector2(1, 0), new THREE.Vector2(1, 1), new THREE.Vector2(0, 0)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(1, 1), new THREE.Vector2(0, 1)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(1, 1), new THREE.Vector2(0, 1)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(1, 0), new THREE.Vector2(1, 1)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(1, 0), new THREE.Vector2(1, 1)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(1, 1), new THREE.Vector2(0, 1)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(1, 0), new THREE.Vector2(1, 1)],
		[new THREE.Vector2(0, 0), new THREE.Vector2(1, 1), new THREE.Vector2(0, 1)]
	);
	if (row === 1) geometry.vertices.slice(4).forEach((v) => { v.y += 0.05; });
	if (row === 2 && h !== 2) geometry.vertices.slice(4).forEach((v, index) => { if (index < 8) v.y -= 0.1; });
	if (row === 3 && h !== 2) { geometry.vertices.slice(4).forEach((v, index) => { if (index < 8) v.y -= 0.1; }); geometry.rotateX(-0.1); geometry.translate(0, -0.1, 0); }
	if (row === 4 && h !== 2) { geometry.rotateX(-0.2); geometry.translate(0, -0.19, 0); }
	geometry.computeFaceNormals();
	geometry.computeVertexNormals();
	return geometry;
}

function keyTexture(code: string, w: number, h: number, background: string, foreground: string): THREE.CanvasTexture {
	const scale = 128;
	const canvas = document.createElement('canvas');
	canvas.width = Math.max(1, Math.round(w * scale));
	canvas.height = Math.max(1, Math.round(h * scale));
	const context = canvas.getContext('2d');
	if (!context) throw new Error('Unable to create key texture');
	context.fillStyle = background;
	context.fillRect(0, 0, canvas.width, canvas.height);
	const curve = context.createLinearGradient(0, 0, canvas.width, 0);
	curve.addColorStop(0, 'rgba(255,255,255,.2)');
	curve.addColorStop(.4, 'rgba(255,255,255,0)');
	curve.addColorStop(.6, 'rgba(0,0,0,0)');
	curve.addColorStop(1, 'rgba(0,0,0,.15)');
	context.fillStyle = curve;
	context.fillRect(0, 0, canvas.width, canvas.height);
	const shine = context.createLinearGradient(0, 0, 0, canvas.height);
	shine.addColorStop(0, 'rgba(255,255,255,0)');
	shine.addColorStop(.5, 'rgba(255,255,255,.12)');
	shine.addColorStop(.85, 'rgba(255,255,255,.35)');
	shine.addColorStop(1, 'rgba(255,255,255,0)');
	context.fillStyle = shine;
	context.fillRect(canvas.width * .96, 0, canvas.width, canvas.height);
	let character = legendChars[code] || '';
	if (code === 'KC_BSPC' && w <= 1) character = legendChars.KC_BSISO;
	if (code === 'KC_ENT' && w <= 1) character = legendChars.KC_ENISO;
	if (character.length > 1) character = String.fromCharCode(parseInt(character, 16));
	context.font = `80px legends, sans-serif`;
	context.fillStyle = foreground;
	context.textAlign = 'left';
	context.textBaseline = 'alphabetic';
	context.fillText(character, 20, 80 + (/^KC_[A-Z]$/.test(code) ? 25 : 0));
	const texture = new THREE.CanvasTexture(canvas);
	texture.minFilter = THREE.NearestMipmapNearestFilter;
	texture.needsUpdate = true;
	return texture;
}

function square(x: number, y: number, w: number, h: number): THREE.Path {
	const path = new THREE.Path();
	path.moveTo(x - .05, y - .05); path.lineTo(x + w + .05, y - .05); path.lineTo(x + w + .05, y + h + .05); path.lineTo(x - .05, y + h + .05); path.lineTo(x - .05, y - .05);
	return path;
}

function arrows(x: number, y: number): THREE.Path {
	const path = new THREE.Path();
	path.moveTo(x - .05, y + .05); path.lineTo(x - .05, y - 1.05); path.lineTo(x + .95, y - 1.05); path.lineTo(x + .95, y - .05); path.lineTo(x + 2.05, y - .05); path.lineTo(x + 2.05, y + .95); path.lineTo(x - .05, y + .95); path.lineTo(x - .05, y + .05);
	return path;
}

function caseMesh(textures: THREE.Texture[]): THREE.Mesh {
	const bezel = .25;
	const width = (layoutData as { width: number }).width + bezel * 2;
	const depth = (layoutData as { height: number }).height + bezel * 2;
	const shape = new THREE.Shape();
	shape.moveTo(0, 0); shape.lineTo(width, 0); shape.lineTo(width, depth); shape.lineTo(0, depth); shape.lineTo(0, 0);
	shape.holes = [square(bezel, bezel, 1, 1), square(bezel + 2, bezel, 4, 1), square(bezel + 6.5, bezel, 4, 1), square(bezel + 11, bezel, 4, 1), square(bezel + 15.25, bezel + 1.25, 3, 2), arrows(bezel + 15.25, bezel + 6.2), square(bezel, bezel + 1.25, 15, 5), square(bezel + 18.5, bezel + 1.25, 4, 5)];
	const geometry = new THREE.ExtrudeGeometry(shape, { depth: 1, steps: 1, bevelEnabled: true, bevelSize: .04, bevelThickness: .04, bevelSegments: 1 });
	geometry.vertices.forEach((vertex) => { if (vertex.z > .5 && vertex.y < .7) vertex.z += .67; });
	geometry.faces.forEach((face) => { face.materialIndex = face.normal.z ? 0 : 1; });
	const [albedo, roughness, ao, shadow] = textures;
	const top = new THREE.MeshPhysicalMaterial({ color: '#c5c7c8', map: albedo, roughnessMap: roughness, aoMap: ao, metalness: .4, aoMapIntensity: .4, envMapIntensity: .1 } as any);
	const side = new THREE.MeshPhysicalMaterial({ color: '#c5c7c8', map: albedo, roughnessMap: roughness, aoMap: shadow, metalness: .4, aoMapIntensity: .6 } as any);
	const mesh = new THREE.Mesh(geometry, [top, side]);
	mesh.rotation.x = Math.PI / 2;
	mesh.position.set(-bezel, 0, -bezel);
	return mesh;
}

export function initKeyboard(container: HTMLElement): KeyboardHandle {
	let disposed = false;
	let frame = 0;
	let previous = performance.now();
	const keys: KeyState[] = [];
	const keyByCode = new Map<string, KeyState[]>();
	const loader = new THREE.TextureLoader();
	const textures: THREE.Texture[] = [];
	try {
		if (!('WebGLRenderingContext' in window)) throw new Error('WebGL is unavailable');
		const scene = new THREE.Scene();
		const renderer = new THREE.WebGLRenderer({ alpha: true, antialias: true, logarithmicDepthBuffer: true });
		renderer.setClearColor(0x000000, 0);
		renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
		container.appendChild(renderer.domElement);
		const camera = new THREE.PerspectiveCamera(52, 1, 1, 1000);
		camera.position.set(0, 10, 12);
		camera.lookAt(0, 1, 0);
		scene.add(new THREE.AmbientLight(0xffffff, .5));
		const primary = new THREE.DirectionalLight(0xdddddd, .7); primary.position.set(5, 10, 10); scene.add(primary);
		const secondary = new THREE.DirectionalLight(0xffffff, .2); secondary.position.set(-4, 3, -10); scene.add(secondary);
		const board = new THREE.Group();
		board.rotation.x = THREE.MathUtils.degToRad(6);
		board.position.set(-(layoutData as { width: number }).width / 2, Math.sin(THREE.MathUtils.degToRad(6)) * 6.75 + 1, 0);
		scene.add(board);
		const load = (url: string, repeat = false) => {
			const texture = loader.load(url);
			if (repeat) { texture.wrapS = THREE.RepeatWrapping; texture.wrapT = THREE.RepeatWrapping; texture.repeat.set(.1, .1); texture.rotation = Math.PI / 2; }
			textures.push(texture);
			return texture;
		};
		const albedo = load(albedoUrl, true);
		const roughness = load(roughnessUrl, true);
		const ao = load(aoUrl, true);
		const keyShadow = load(keyShadowUrl);
		board.add(caseMesh([albedo, roughness, ao, keyShadow]));
		const plate = new THREE.Mesh(new THREE.PlaneGeometry((layoutData as { width: number }).width, (layoutData as { height: number }).height), new THREE.MeshLambertMaterial({ color: 0x080808 }));
		plate.rotation.x = -Math.PI / 2;
		plate.position.set((layoutData as { width: number }).width / 2, -.5, (layoutData as { height: number }).height / 2);
		board.add(plate);
		const shadowTexture = load(boardShadowUrl);
		const shadow = new THREE.Mesh(new THREE.PlaneGeometry(32, 31.5), new THREE.MeshBasicMaterial({ map: shadowTexture, transparent: true }));
		shadow.rotation.x = -Math.PI / 2;
		shadow.position.set(0, .01, 3);
		scene.add(shadow);
		for (let index = 0; index < layout.length; index += 1) {
			const def = layout[index];
			const code = keymap[index];
			if (!code) continue;
			const width = def.w || 1;
			const height = def.h || 1;
			const swatch = colorway[overrides[code] || (mods.has(code) ? 'mods' : 'base')];
			const active = { background: '#2fa658', color: '#effff3' };
			const baseTexture = keyTexture(code, width, height, swatch.background, swatch.color);
			const activeTexture = keyTexture(code, width, height, active.background, active.color);
			textures.push(baseTexture, activeTexture);
			const materials = [new THREE.MeshStandardMaterial({ color: active.background, aoMap: keyShadow, aoMapIntensity: .4 }), new THREE.MeshLambertMaterial({ map: activeTexture }), new THREE.MeshStandardMaterial({ color: swatch.background, aoMap: keyShadow, aoMapIntensity: .4 }), new THREE.MeshLambertMaterial({ map: baseTexture })];
			const row = Math.min(4, Math.max(1, Math.floor(def.y) || 1));
			const mesh = new THREE.Mesh(capGeometry(width, height, row), materials);
			mesh.position.set(def.x, -.05, def.y);
			board.add(mesh);
			const state: KeyState = { mesh, code, state: INITIAL, w: width, h: height, background: swatch.background, foreground: swatch.color };
			keys.push(state);
			const duplicates = keyByCode.get(code) || [];
			duplicates.push(state);
			keyByCode.set(code, duplicates);
		}
		void (async () => {
			try {
				const face = new FontFace('legends', `url(${legendsFontUrl})`);
				await face.load();
				document.fonts.add(face);
				keys.forEach((key) => {
					const material = key.mesh.material as THREE.Material[];
					const base = keyTexture(key.code, key.w, key.h, key.background, key.foreground);
					const active = keyTexture(key.code, key.w, key.h, '#2fa658', '#effff3');
					const oldBase = (material[3] as THREE.MeshLambertMaterial).map;
					const oldActive = (material[1] as THREE.MeshLambertMaterial).map;
					(material[3] as THREE.MeshLambertMaterial).map = base;
					(material[1] as THREE.MeshLambertMaterial).map = active;
					oldBase?.dispose();
					oldActive?.dispose();
					textures.push(base, active);
				});
			} catch {}
		})();
		const resize = () => {
			const width = Math.max(1, container.clientWidth);
			const height = Math.max(1, container.clientHeight);
			camera.aspect = width / height;
			camera.updateProjectionMatrix();
			renderer.setSize(width, height, false);
		};
		const observer = new ResizeObserver(resize);
		observer.observe(container);
		resize();
		const setState = (eventCode: string, state: number) => {
			const code = (qmkCodes as Record<string, string>)[eventCode] || eventCode;
			keyByCode.get(code)?.forEach((key) => { key.state = state; });
		};
		const release = (eventCode: string) => setState(eventCode, UP);
		const press = (eventCode: string) => setState(eventCode, DOWN);
		const highlight = (eventCode: string, durationMs = 150) => {
			const code = (qmkCodes as Record<string, string>)[eventCode] || eventCode;
			keyByCode.get(code)?.forEach((key) => {
				if (key.timer) window.clearTimeout(key.timer);
				key.state = DOWN;
				key.timer = window.setTimeout(() => { if (!disposed) key.state = UP; }, Math.max(0, durationMs));
			});
		};
		const animate = (now: number) => {
			if (disposed) return;
			const delta = Math.min(50, now - previous) / 16.6667;
			previous = now;
			keys.forEach((key) => {
				const materials = key.mesh.material as THREE.Material[];
				if (key.state === DOWN) { key.mesh.position.y = Math.max(-.3, key.mesh.position.y - .1 * delta); if (key.mesh.position.y <= -.3) key.state = PRESSED; }
				if (key.state === UP) { key.mesh.position.y = Math.min(-.05, key.mesh.position.y + .1 * delta); if (key.mesh.position.y >= -.05) key.state = INITIAL; }
				const active = key.state !== INITIAL;
				(key.mesh.geometry as THREE.Geometry).faces.forEach((face: THREE.Face3, index: number) => { face.materialIndex = index < 6 ? (active ? 1 : 3) : (active ? 0 : 2); });
				(key.mesh.geometry as any).groupsNeedUpdate = true;
				materials.forEach((material) => { material.needsUpdate = true; });
			});
			try { renderer.render(scene, camera); } catch { return; }
			frame = requestAnimationFrame(animate);
		};
		frame = requestAnimationFrame(animate);
		return {
			press,
			release,
			highlight,
			destroy() {
				if (disposed) return;
				disposed = true;
				cancelAnimationFrame(frame);
				observer.disconnect();
				keys.forEach((key) => { if (key.timer) window.clearTimeout(key.timer); });
				scene.traverse((object) => { const mesh = object as THREE.Mesh; if (mesh.geometry) mesh.geometry.dispose(); if (mesh.material) (Array.isArray(mesh.material) ? mesh.material : [mesh.material]).forEach((material) => material.dispose()); });
				textures.forEach((texture) => texture.dispose());
				renderer.dispose();
				renderer.domElement.remove();
			}
		};
	} catch (error) {
		console.error('KeySim keyboard initialization failed', error);
		return { press() {}, release() {}, highlight() {}, destroy() {} };
	}
}
