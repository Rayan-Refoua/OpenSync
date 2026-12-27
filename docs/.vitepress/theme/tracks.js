import {
  WebGLRenderer,
  Scene,
  Group,
  PerspectiveCamera,
  CanvasTexture,
  SRGBColorSpace,
  Mesh,
  MeshBasicMaterial,
  ExtrudeGeometry,
  Shape,
  ShapeGeometry,
  Vector3,
} from 'three'

// All tracks share the same transient positions, with different microphone envelopes.
const tracks = [
  { label: 'CAM A', row: 1, hue: '#67ceff', x: -40, shift: -96 },
  { label: 'CAM B', row: 0, hue: '#9e91ff', x: 60, shift: 65 },
  { label: 'CAM C', row: 2, hue: '#48e2d4', x: -12, shift: -85 },
  { label: 'REC 01', row: -1, hue: '#7fa7ff', x: -76, shift: 68 },
]
const width = 790
const height = 114
const amplitude = (x) => Math.abs(Math.sin(x * 178.4) * Math.cos(x * 1.615))

function face(track, image) {
  const tile = document.createElement('canvas')
  tile.width = width * 2
  tile.height = height * 2
  const ctx = tile.getContext('2d')
  ctx.scale(2, 2)
  const { hue, row, label } = track
  const gradient = ctx.createLinearGradient(0, 0, width, height)
  gradient.addColorStop(0, '#192534')
  gradient.addColorStop(0.5, '#0f1725')
  gradient.addColorStop(1, '#101725')
  ctx.fillStyle = gradient
  ctx.fillRect(0, 0, width, height)
  ctx.fillStyle = hue + '17'
  ctx.fillRect(0, 0, width, height)
  ctx.fillStyle = hue
  ctx.fillRect(0, 0, 5, height)
  ctx.strokeStyle = hue
  ctx.lineWidth = 2.4
  ctx.beginPath()
  if (row >= 0) {
    ctx.roundRect(39, 27, 24, 17, 3)
    ctx.moveTo(63, 34)
    ctx.lineTo(72, 28)
    ctx.lineTo(72, 44)
    ctx.lineTo(63, 38)
  } else {
    const bars = [5, 14, 24, 10, 18, 6]
    bars.forEach((size, i) => {
      ctx.moveTo(40 + i * 6, 36 - size / 2)
      ctx.lineTo(40 + i * 6, 36 + size / 2)
    })
  }
  ctx.stroke()
  ctx.font = '500 18px "IBM Plex Mono", monospace'
  ctx.textAlign = 'center'
  ctx.fillText(label, 56, 80)
  ctx.fillStyle = hue + '44'
  ctx.fillRect(108, 0, 1, height)
  if (row >= 0) {
    ctx.drawImage(image, 215, [4, 415, 857][row], 824, 396, 110, 0, 237, height)
  }
  const left = row < 0 ? 123 : 355
  ctx.fillStyle = hue + '22'
  for (let x = left; x < width; x += 38) ctx.fillRect(x, 0, 0.8, height)
  ctx.fillStyle = hue + '88'
  ctx.fillRect(left, 57, width - left, 1)
  ctx.fillStyle = hue
  for (let x = left; x < width - 8; x += 1.5) {
    const t = x + track.x
    const peak = Math.pow(Math.abs(Math.cos((t - 471) * 0.023)), 5)
    const shape = 4 + peak * 25 + 9 * Math.sin(t * 0.081 + row) ** 2 + 11 * Math.sin(t * 0.043) ** 4
    const top = shape * (0.28 + amplitude(t + row) * 0.99)
    const bottom = shape * (0.3 + amplitude(28 - t + row) * 0.91)
    ctx.fillRect(x, 57 - top, 1.34, top + bottom)
  }
  const sheen = ctx.createLinearGradient(0, 0, 0, height)
  sheen.addColorStop(0, hue + '90')
  sheen.addColorStop(0.025, hue + '22')
  sheen.addColorStop(0.3, '#ffffff04')
  sheen.addColorStop(0.84, '#00000008')
  sheen.addColorStop(0.98, hue + '18')
  sheen.addColorStop(1, hue + '85')
  ctx.fillStyle = sheen
  ctx.fillRect(0, 0, width, height)
  const texture = new CanvasTexture(tile)
  texture.colorSpace = SRGBColorSpace
  texture.anisotropy = 4
  return texture
}

function outline() {
  const x = width / 2,
    y = height / 2,
    r = 9
  const shape = new Shape()
  shape.moveTo(-x + r, -y)
  shape.lineTo(x - r, -y)
  shape.quadraticCurveTo(x, -y, x, -y + r)
  shape.lineTo(x, y - r)
  shape.quadraticCurveTo(x, y, x - r, y)
  shape.lineTo(-x + r, y)
  shape.quadraticCurveTo(-x, y, -x, y - r)
  shape.lineTo(-x, -y + r)
  shape.quadraticCurveTo(-x, -y, -x + r, -y)
  return shape
}

export function mountTracks(canvas, image, setProgress) {
  const renderer = new WebGLRenderer({ canvas, alpha: true, antialias: true })
  const scene = new Scene()
  const camera = new PerspectiveCamera(24, 1.32, 900, 3200)
  camera.position.z = 1920
  const group = new Group()
  scene.add(group)
  const shape = outline()
  const body = new ExtrudeGeometry(shape, { depth: 12, bevelSize: 2, bevelThickness: 2, bevelSegments: 3 })
  const surface = new ShapeGeometry(shape)
  const uv = surface.attributes.uv
  for (let i = 0; i < uv.count; i++) uv.setXY(i, uv.getX(i) / width + 0.5, uv.getY(i) / height + 0.5)
  const light = { value: [0.56, 1] }
  const plates = tracks.map((track) => {
    const side = new MeshBasicMaterial({ color: '#243348' })
    const rim = new MeshBasicMaterial({ color: track.hue })
    const plate = new Mesh(body, [rim, side])
    const glass = new MeshBasicMaterial({ map: face(track, image) })
    // Refract the edge of the signal and reflect the light of the playhead.
    // The effect samples the existing texture in the same draw call.
    glass.onBeforeCompile = (shader) => {
      shader.uniforms.light = light
      shader.fragmentShader =
        'uniform vec2 light;\n' +
        shader.fragmentShader.replace(
          '#include <map_fragment>',
          `
        float distanceToHead = abs(gl_FragCoord.x / light.y - light.x);
        vec2 uv = vMapUv;
        float edge = pow(abs(uv.y - 0.5) * 2.0, 10.0);
        uv.y += (0.5 - uv.y) * edge * 0.048;
        vec4 strip = texture2D(map, uv);
        float glint = pow(max(0.0, 1.0 - distanceToHead * 3.0), 3.0);
        strip.rgb += vec3(0.18, 0.58, 0.9) * (0.085 * glint + edge * (0.075 + glint * 0.45));
        diffuseColor *= strip;
      `,
        )
    }
    const front = new Mesh(surface, glass)
    front.position.z = 14.2
    plate.add(front)
    group.add(plate)
    return plate
  })
  let frame = 0,
    start = 0,
    progress = 1,
    x = 0,
    y = 0,
    targetX = 0,
    targetY = 0
  const motion = matchMedia('(prefers-reduced-motion: reduce)')
  const playhead = canvas.parentElement.querySelector('.syncHead')
  function render(now) {
    frame = 0
    x += (targetX - x) * 0.12
    y += (targetY - y) * 0.12
    if (progress < 1) progress = Math.min(1, (now - start) / 1900)
    group.rotation.set(-0.31 + y * 0.09, -0.39 + x * 0.14, 0.205 + x * 0.023, 'ZXY')
    group.position.x = -12
    plates.forEach((plate, i) => {
      const t = Math.max(0, Math.min(1, (progress - i * 0.075) / 0.75))
      const displacement = Math.sin(Math.PI * t) ** 2
      plate.position.set(tracks[i].x + tracks[i].shift * displacement, 205 - 137 * i, 0)
    })
    group.updateMatrixWorld()
    const point = new Vector3(76, 0, 15).applyMatrix4(group.matrixWorld).project(camera)
    light.value[0] = (point.x + 1) / 2
    light.value[1] = canvas.width
    renderer.render(scene, camera)
    playhead.style.left = (point.x + 1) * 50 + '%'
    playhead.style.opacity = progress < 0.78 ? 0.33 : 1
    if (progress < 1 || Math.abs(targetX - x) + Math.abs(targetY - y) > 0.001) schedule()
    if (progress === 1 && start) {
      start = 0
      setProgress(false)
    }
  }
  function schedule() {
    if (!frame) frame = requestAnimationFrame(render)
  }
  function resize() {
    const w = Math.min(2000, Math.round(canvas.clientWidth * Math.min(devicePixelRatio, 2)))
    renderer.setSize(w, Math.round(w / 1.32), false)
    schedule()
  }
  function replay() {
    if (progress < 1) return
    setProgress(true)
    progress = 0
    start = performance.now()
    schedule()
  }
  function move(e) {
    if (motion.matches || e.pointerType !== 'mouse') return
    const bounds = canvas.getBoundingClientRect()
    targetX = (e.clientX - bounds.left) / bounds.width - 0.5
    targetY = (e.clientY - bounds.top) / bounds.height - 0.5
    schedule()
  }
  function leave() {
    targetX = targetY = 0
    schedule()
  }
  const observer = new ResizeObserver(resize)
  observer.observe(canvas)
  canvas.addEventListener('pointermove', move)
  canvas.addEventListener('pointerleave', leave)
  resize()
  return {
    replay,
    dispose() {
      observer.disconnect()
      cancelAnimationFrame(frame)
      canvas.removeEventListener('pointermove', move)
      canvas.removeEventListener('pointerleave', leave)
      scene.traverse((obj) => {
        if (!obj.isMesh) return
        obj.geometry.dispose()
        for (const material of [obj.material].flat()) {
          material.map?.dispose()
          material.dispose()
        }
      })
      renderer.dispose()
    },
  }
}
