; 入力テスト ROM
;
; NMI ごとにコントローラ1の 8 ボタンを読み、結果を RAM に書いて画面に出す。
; nes-go の結合テスト（test/it/input_test.go）が、入力スクリプトで押したボタンが
; CPU から読めることを確かめるのに使う。
;
; RAM:
;   $0010  直近の NMI で読んだボタン（bit 7 から A B SELECT START UP DOWN LEFT RIGHT）
;   $0011  これまでに一度でも押されたボタン（$0010 の OR）
;   $0012  NMI の回数（256 で 0 に戻る）
; 画面:
;   8 ボタンぶんの枠を横に並べ、押している間だけ塗りつぶす（左から A B SELECT START UP DOWN LEFT RIGHT）
;
; ビルド: ca65 input.s && ld65 -C nrom.cfg -o input.nes input.o

PPUCTRL   = $2000
PPUMASK   = $2001
PPUSTATUS = $2002
PPUSCROLL = $2005
PPUADDR   = $2006
PPUDATA   = $2007
JOYPAD1   = $4016

buttons   = $10
history   = $11
nmicount  = $12
index     = $13
mask      = $14

TILE_FRAME = $01
TILE_FILL  = $02
BOX_ROW_ADDR = $21C4            ; ネームテーブル0 の 14 行目・4 列目

.segment "HEADER"
    .byte "NES", $1A
    .byte $01                   ; PRG-ROM 16KB
    .byte $01                   ; CHR-ROM 8KB
    .byte $00                   ; マッパー0・水平ミラーリング
    .byte $00
    .byte $00, $00, $00, $00, $00, $00, $00, $00

.segment "CODE"
reset:
    sei
    cld
    ldx #$FF
    txs
    inx                         ; X = 0
    stx PPUCTRL
    stx PPUMASK
    lda #$40
    sta $4017                   ; APU のフレームカウンタ IRQ を止める

    bit PPUSTATUS
@vblank1:
    bit PPUSTATUS
    bpl @vblank1

    ; RAM（$0000〜$07FF）を 0 にする
    lda #$00
@clear:
    sta $0000, x
    sta $0100, x
    sta $0200, x
    sta $0300, x
    sta $0400, x
    sta $0500, x
    sta $0600, x
    sta $0700, x
    inx
    bne @clear

@vblank2:
    bit PPUSTATUS
    bpl @vblank2

    ; パレット: 背景は黒、色 1 は白
    lda #$3F
    sta PPUADDR
    lda #$00
    sta PPUADDR
    ldx #$00
@palette:
    lda palette, x
    sta PPUDATA
    inx
    cpx #$04
    bne @palette

    ; ネームテーブル0 と属性テーブルを 0 にする
    lda #$20
    sta PPUADDR
    lda #$00
    sta PPUADDR
    ldy #$04
    ldx #$00
@nametable:
    sta PPUDATA
    inx
    bne @nametable
    dey
    bne @nametable

    jsr draw_boxes

    ; VBlank に入ってから描画を有効にする（v を戻してから表示を始めるため）
    bit PPUSTATUS
@vblank3:
    bit PPUSTATUS
    bpl @vblank3

    lda #$00
    sta PPUSCROLL
    sta PPUSCROLL
    lda #%10000000              ; NMI を有効にする
    sta PPUCTRL
    lda #%00001010              ; 背景を表示（左端 8 ドットも）
    sta PPUMASK

forever:
    jmp forever

nmi:
    pha
    txa
    pha
    tya
    pha

    ; コントローラ1 をラッチして 8 ビット読む（最初が A）
    lda #$01
    sta JOYPAD1
    lda #$00
    sta JOYPAD1
    ldx #$08
@read:
    lda JOYPAD1
    lsr a
    rol buttons
    dex
    bne @read

    lda history
    ora buttons
    sta history
    inc nmicount

    jsr draw_boxes

    lda #$00
    sta PPUSCROLL
    sta PPUSCROLL
    lda #%10000000
    sta PPUCTRL

    pla
    tay
    pla
    tax
    pla
irq:
    rti

; 8 ボタンぶんの枠を 3 列おきに描く。押しているボタンは塗りつぶす
draw_boxes:
    lda #$80
    sta mask
    lda #$00
    sta index
@loop:
    lda #>BOX_ROW_ADDR
    sta PPUADDR
    lda index
    asl a
    adc index                   ; index * 3（index < 8 なのでキャリーは立たない）
    adc #<BOX_ROW_ADDR
    sta PPUADDR
    lda buttons
    and mask
    beq @released
    lda #TILE_FILL
    bne @write
@released:
    lda #TILE_FRAME
@write:
    sta PPUDATA
    lsr mask
    inc index
    lda index
    cmp #$08
    bne @loop
    rts

.segment "RODATA"
palette:
    .byte $0F, $30, $30, $30

.segment "VECTORS"
    .word nmi
    .word reset
    .word irq

.segment "CHARS"
    ; タイル 0: 何も無い
    .res 16, $00
    ; タイル 1: 枠
    .byte %11111111, %10000001, %10000001, %10000001, %10000001, %10000001, %10000001, %11111111
    .res 8, $00
    ; タイル 2: 塗りつぶし
    .res 8, $FF
    .res 8, $00
