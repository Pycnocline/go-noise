package main

import (
	"bufio"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/ojrac/opensimplex-go"
)

// -----------------------------------------------------------------------------
// 数学与基础工具函数
// -----------------------------------------------------------------------------

func clamp(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func getSeamlessNoise(x, y, w, h, freq float64, noise opensimplex.Noise) float64 {
	angleX, angleY := (x/w)*2.0*math.Pi, (y/h)*2.0*math.Pi
	radiusX, radiusY := (w*freq)/(2.0*math.Pi), (h*freq)/(2.0*math.Pi)
	return noise.Eval4(math.Cos(angleX)*radiusX, math.Sin(angleX)*radiusX, math.Cos(angleY)*radiusY, math.Sin(angleY)*radiusY)
}

// -----------------------------------------------------------------------------
// 高级噪声生成核心
// -----------------------------------------------------------------------------

func generateNoiseValue(x, y, w, h float64, octaves int, persistence, lacunarity, freq, redistribution float64, seamless bool, noiseType string, noise opensimplex.Noise) float64 {
	var total, amplitude, maxValue float64 = 0, 1.0, 0
	var frequency = freq
	var weight = 1.0

	for i := 0; i < octaves; i++ {
		var n float64
		if seamless {
			n = getSeamlessNoise(x, y, w, h, frequency, noise)
		} else {
			n = noise.Eval2(x*frequency, y*frequency)
		}

		switch noiseType {
		case "Turbulence (湍流/云彩)":
			n = math.Abs(n)
			total += n * amplitude
		case "Ridge (山脉/脊状)":
			n = 1.0 - math.Abs(n)
			n *= n
			n *= weight
			weight = clamp(n*2.0, 0.0, 1.0)
			total += n * amplitude
		default: // Standard FBM
			total += n * amplitude
		}

		maxValue += amplitude
		amplitude *= persistence
		frequency *= lacunarity
	}

	finalVal := total / maxValue

	if noiseType == "Standard FBM (标准)" {
		finalVal = (finalVal + 1.0) / 2.0
	}

	// 应用重分布指数 (控制深浅分布)
	// 防止底数为负数导致 NaN 错误
	finalVal = clamp(finalVal, 0.0, 1.0)
	finalVal = math.Pow(finalVal, redistribution)

	return finalVal
}

// -----------------------------------------------------------------------------
// 遮罩与颜色映射
// -----------------------------------------------------------------------------

func applyIslandMask(x, y, w, h float64, val float64) float64 {
	dx, dy := math.Abs(x/w-0.5)*2.0, math.Abs(y/h-0.5)*2.0
	dist := math.Sqrt(dx*dx + dy*dy)
	dist = clamp(dist, 0, 1)
	mask := 1.0 - math.Pow(dist, 3.0)
	return val * mask
}

func getColor(val float64, theme string) color.RGBA {
	val = clamp(val, 0, 1)
	v := uint8(val * 255)

	switch theme {
	case "Terrain (真实地形)":
		if val < 0.3 {
			return color.RGBA{20, 60, 180, 255}
		}
		if val < 0.4 {
			return color.RGBA{40, 100, 210, 255}
		}
		if val < 0.45 {
			return color.RGBA{210, 190, 130, 255}
		}
		if val < 0.65 {
			return color.RGBA{60, 160, 70, 255}
		}
		if val < 0.8 {
			return color.RGBA{110, 100, 90, 255}
		}
		return color.RGBA{240, 240, 255, 255}
	case "Heatmap (热力图)":
		if val < 0.25 {
			return color.RGBA{0, 0, uint8(val * 4 * 255), 255}
		}
		if val < 0.5 {
			return color.RGBA{0, uint8((val - 0.25) * 4 * 255), 255, 255}
		}
		if val < 0.75 {
			return color.RGBA{uint8((val - 0.5) * 4 * 255), 255, uint8(255 - (val-0.5)*4*255), 255}
		}
		return color.RGBA{255, uint8(255 - (val-0.75)*4*255), 0, 255}
	default:
		return color.RGBA{v, v, v, 255}
	}
}

// -----------------------------------------------------------------------------
// 法线贴图生成
// -----------------------------------------------------------------------------

func generateNormalMap(heightMap [][]float64, width, height int, strength float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			left := heightMap[(x-1+width)%width][y]
			right := heightMap[(x+1)%width][y]
			up := heightMap[x][(y-1+height)%height]
			down := heightMap[x][(y+1)%height]

			dx, dy := (left-right)*strength, (up-down)*strength
			dz := 1.0

			length := math.Sqrt(dx*dx + dy*dy + dz*dz)
			nx, ny, nz := dx/length, dy/length, dz/length

			r := uint8((nx + 1.0) / 2.0 * 255)
			g := uint8((ny + 1.0) / 2.0 * 255)
			b := uint8((nz + 1.0) / 2.0 * 255)

			img.Set(x, y, color.RGBA{r, g, b, 255})
		}
	}
	return img
}

// -----------------------------------------------------------------------------
// 辅助验证器
// -----------------------------------------------------------------------------

func validateFloat(val interface{}) error {
	if _, err := strconv.ParseFloat(val.(string), 64); err != nil {
		return fmt.Errorf("必须输入一个有效的小数或整数")
	}
	return nil
}

func validateInt(val interface{}) error {
	if _, err := strconv.Atoi(val.(string)); err != nil {
		return fmt.Errorf("必须输入一个有效的整数")
	}
	return nil
}

// -----------------------------------------------------------------------------
// 主程序
// -----------------------------------------------------------------------------

func main() {
	fmt.Println("🌊 欢迎使用高级程序化噪声生成工具 (全功能版) 🌊")
	fmt.Println("--------------------------------------------------")

	var answers struct {
		Resolution     string
		NoiseType      string
		ColorTheme     string
		Seamless       bool
		IslandMask     bool
		GenNormal      bool
		Scale          string
		Octaves        string
		Persistence    string
		Lacunarity     string
		Redistribution string
		BatchSize      string
	}

	qs := []*survey.Question{
		// 基础设置
		{Name: "Resolution", Prompt: &survey.Select{Message: "1. 选择生成分辨率:", Options: []string{"256x256", "512x512", "1024x1024", "2048x2048"}, Default: "512x512"}},
		{Name: "NoiseType", Prompt: &survey.Select{Message: "2. 选择噪声形态算法:", Options: []string{"Standard FBM (标准)", "Ridge (山脉/脊状)", "Turbulence (湍流/云彩)"}}},
		{Name: "ColorTheme", Prompt: &survey.Select{Message: "3. 选择颜色映射方案:", Options: []string{"Grayscale (纯灰阶)", "Terrain (真实地形)", "Heatmap (热力图)"}}},
		{Name: "Seamless", Prompt: &survey.Confirm{Message: "4. 是否启用四方连续(无缝拼接)?", Default: false}},
		{Name: "IslandMask", Prompt: &survey.Confirm{Message: "5. 是否叠加岛屿边缘遮罩?", Default: false}},
		{Name: "GenNormal", Prompt: &survey.Confirm{Message: "6. 是否同时导出法线贴图 (Normal Map)?", Default: false}},

		// 高级数学参数设置 (带有默认值，可以直接回车跳过)
		{Name: "Scale", Prompt: &survey.Input{Message: "7. 全局缩放比例 (频率) [推荐: 0.015]:", Default: "0.015"}, Validate: validateFloat},
		{Name: "Octaves", Prompt: &survey.Input{Message: "8. 细节层数 (Octaves) [推荐: 6]:", Default: "6"}, Validate: validateInt},
		{Name: "Persistence", Prompt: &survey.Input{Message: "9. 粗糙度/振幅衰减 (Persistence) [推荐: 0.5]:", Default: "0.5"}, Validate: validateFloat},
		{Name: "Lacunarity", Prompt: &survey.Input{Message: "10. 空隙度/频率增长 (Lacunarity) [推荐: 2.0]:", Default: "2.0"}, Validate: validateFloat},
		{Name: "Redistribution", Prompt: &survey.Input{Message: "11. 深度分布指数 (Redistribution) [>1 变平, <1 变尖, 推荐: 1.0]:", Default: "1.0"}, Validate: validateFloat},

		// 批量生成
		{Name: "BatchSize", Prompt: &survey.Input{Message: "12. 批量生成数量:", Default: "1"}, Validate: validateInt},
	}

	err := survey.Ask(qs, &answers)
	if err != nil {
		fmt.Println("已取消操作。")
		return
	}

	// 转换字符串参数为正确的数据类型
	resParts := strings.Split(answers.Resolution, "x")
	width, _ := strconv.Atoi(resParts[0])
	height, _ := strconv.Atoi(resParts[1])
	scale, _ := strconv.ParseFloat(answers.Scale, 64)
	octaves, _ := strconv.Atoi(answers.Octaves)
	persistence, _ := strconv.ParseFloat(answers.Persistence, 64)
	lacunarity, _ := strconv.ParseFloat(answers.Lacunarity, 64)
	redistribution, _ := strconv.ParseFloat(answers.Redistribution, 64)
	batch, _ := strconv.Atoi(answers.BatchSize)

	baseSeed := time.Now().UnixNano()

	fmt.Printf("\n⚙️  开始生成... 共 %d 项任务 (缩放: %.3f, 分布指数: %.2f)\n", batch, scale, redistribution)

	for b := 0; b < batch; b++ {
		currentSeed := baseSeed + int64(b)
		noiseGen := opensimplex.NewNormalized(currentSeed)

		img := image.NewRGBA(image.Rect(0, 0, width, height))
		heightMap := make([][]float64, width)
		for i := range heightMap {
			heightMap[i] = make([]float64, height)
		}

		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				val := generateNoiseValue(float64(x), float64(y), float64(width), float64(height), octaves, persistence, lacunarity, scale, redistribution, answers.Seamless, answers.NoiseType, noiseGen)

				if answers.IslandMask {
					val = applyIslandMask(float64(x), float64(y), float64(width), float64(height), val)
				}

				heightMap[x][y] = val
				img.Set(x, y, getColor(val, answers.ColorTheme))
			}
		}

		fileName := fmt.Sprintf("output_%d.png", currentSeed)
		savePNG(fileName, img)
		fmt.Printf("✅ 已生成图像: %s\n", fileName)

		if answers.GenNormal {
			normalImg := generateNormalMap(heightMap, width, height, 5.0)
			normalName := fmt.Sprintf("output_%d_normal.png", currentSeed)
			savePNG(normalName, normalImg)
			fmt.Printf("✅ 已生成法线: %s\n", normalName)
		}
	}
	fmt.Println("🎉 所有任务执行完毕！")

	fmt.Println("\n按下 回车键(Enter) 退出程序...")
	bufio.NewReader(os.Stdin).ReadBytes('\n')
}

func savePNG(path string, img image.Image) {
	file, err := os.Create(path)
	if err != nil {
		return
	}
	defer file.Close()
	png.Encode(file, img)
}
