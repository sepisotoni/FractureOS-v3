/* Original line drawings on a 24-pixel grid. Pen lifts keep the background
 * transparent on both solid menus and the Horizon scenery. */
typedef struct { signed char x, y; } IconPoint;
typedef struct { const IconPoint *points; unsigned int count; } IconDrawing;

enum {
 ICON_CALENDAR=32, ICON_FORECAST, ICON_PIN, ICON_BACK, ICON_HOURGLASS,
 ICON_BELL, ICON_MONITOR, ICON_PICTURE, ICON_PALETTE, ICON_SLIDERS,
 ICON_CONTRAST, ICON_GLOBE, ICON_CODE, ICON_USB, ICON_RESTART, ICON_CANCEL,
 ICON_FLAG, ICON_START, ICON_PAUSE, ICON_CHECK, ICON_CAPTIONS, ICON_SPEAKER
};

#define LIFT {-1,-1}
#define DRAWING(...) { (const IconPoint[]){__VA_ARGS__}, sizeof((const IconPoint[]){__VA_ARGS__})/sizeof(IconPoint) }
static const IconDrawing menu_drawings[]={
 [ICON_CALENDAR-ICON_CALENDAR]=DRAWING(
  {3,5},{19,5},{20,6},{20,19},{19,20},{3,20},{2,19},{2,6},{3,5},LIFT,
  {6,2},{6,7},LIFT,{16,2},{16,7},LIFT,{3,10},{19,10},LIFT,{6,14},{8,14},LIFT,{13,14},{15,14}),
 [ICON_FORECAST-ICON_CALENDAR]=DRAWING(
  {6,18},{3,17},{1,14},{1,12},{3,9},{6,8},{8,5},{11,4},{14,5},{16,7},{17,10},
  {19,10},{21,12},{21,15},{19,18},{6,18}),
 [ICON_PIN-ICON_CALENDAR]=DRAWING(
  {11,21},{5,13},{4,10},{4,7},{6,4},{9,2},{13,2},{16,4},{18,7},{18,10},{17,13},{11,21},
  LIFT,{10,7},{12,7},{13,8},{13,10},{12,11},{10,11},{9,10},{9,8},{10,7}),
 [ICON_BACK-ICON_CALENDAR]=DRAWING({10,5},{3,12},{10,19},LIFT,{4,12},{20,12}),
 [ICON_HOURGLASS-ICON_CALENDAR]=DRAWING(
  {4,2},{18,2},LIFT,{5,3},{5,6},{9,10},{12,13},{17,17},{17,20},LIFT,
  {17,3},{17,6},{13,10},{10,13},{5,17},{5,20},LIFT,{4,20},{18,20},LIFT,{8,6},{14,6}),
 [ICON_BELL-ICON_CALENDAR]=DRAWING(
  {11,1},{11,3},LIFT,{2,16},{5,12},{5,8},{7,5},{10,3},{12,3},{15,5},{17,8},
  {17,12},{20,16},{2,16},LIFT,{8,19},{10,21},{12,21},{14,19}),
 [ICON_MONITOR-ICON_CALENDAR]=DRAWING(
  {2,3},{20,3},{21,4},{21,15},{20,16},{2,16},{1,15},{1,4},{2,3},LIFT,
  {11,16},{11,20},LIFT,{6,20},{16,20}),
 [ICON_PICTURE-ICON_CALENDAR]=DRAWING(
  {2,3},{20,3},{20,19},{2,19},{2,3},LIFT,{3,16},{8,11},{11,14},{15,9},{19,14},LIFT,{6,7},{7,7}),
 [ICON_PALETTE-ICON_CALENDAR]=DRAWING(
  {9,2},{14,2},{18,4},{21,8},{21,11},{19,13},{15,13},{13,15},{14,18},{13,20},
  {9,21},{5,19},{2,15},{1,10},{3,6},{6,3},{9,2},LIFT,{6,9},{7,9},LIFT,
  {11,6},{12,6},LIFT,{16,8},{17,8},LIFT,{6,14},{7,14}),
 [ICON_SLIDERS-ICON_CALENDAR]=DRAWING(
  {2,5},{20,5},LIFT,{7,2},{7,8},LIFT,{2,12},{20,12},LIFT,{15,9},{15,15},LIFT,
  {2,19},{20,19},LIFT,{9,16},{9,22}),
 [ICON_CONTRAST-ICON_CALENDAR]=DRAWING(
  {11,2},{15,3},{19,7},{20,11},{19,15},{15,19},{11,20},{7,19},{3,15},{2,11},
  {3,7},{7,3},{11,2},{11,20},LIFT,{13,4},{13,18},LIFT,{15,5},{15,17},LIFT,{17,7},{17,15}),
 [ICON_GLOBE-ICON_CALENDAR]=DRAWING(
  {8,2},{14,2},{18,5},{20,9},{20,13},{18,17},{14,20},{8,20},{4,17},{2,13},{2,9},
  {4,5},{8,2},LIFT,{10,3},{7,8},{7,14},{10,19},LIFT,{12,3},{15,8},{15,14},{12,19},LIFT,{3,11},{19,11}),
 [ICON_CODE-ICON_CALENDAR]=DRAWING({6,6},{1,11},{6,16},LIFT,{16,6},{21,11},{16,16},LIFT,{13,3},{9,19}),
 [ICON_USB-ICON_CALENDAR]=DRAWING(
  {7,2},{15,2},{15,8},LIFT,{7,2},{7,8},LIFT,{4,8},{18,8},{18,13},{15,16},
  {7,16},{4,13},{4,8},LIFT,{11,16},{11,22},LIFT,{10,5},{12,5}),
 [ICON_RESTART-ICON_CALENDAR]=DRAWING(
  {3,10},{5,5},{9,3},{14,3},{18,6},{20,10},{20,14},{17,18},{13,20},{8,20},{5,18},
  LIFT,{2,4},{2,10},{8,10}),
 [ICON_CANCEL-ICON_CALENDAR]=DRAWING({5,5},{17,17},LIFT,{17,5},{5,17}),
 [ICON_FLAG-ICON_CALENDAR]=DRAWING({4,21},{4,3},{9,2},{14,5},{19,4},{19,13},{14,14},{9,11},{4,12}),
 [ICON_START-ICON_CALENDAR]=DRAWING({6,3},{19,11},{6,20},{6,3}),
 [ICON_PAUSE-ICON_CALENDAR]=DRAWING({7,4},{7,19},LIFT,{14,4},{14,19}),
 [ICON_CHECK-ICON_CALENDAR]=DRAWING({2,12},{8,18},{20,5}),
 [ICON_CAPTIONS-ICON_CALENDAR]=DRAWING(
  {2,4},{20,4},{20,18},{2,18},{2,4},LIFT,{5,10},{10,10},LIFT,{14,10},{17,10},LIFT,{5,14},{15,14}),
 [ICON_SPEAKER-ICON_CALENDAR]=DRAWING(
  {2,8},{6,8},{12,3},{12,19},{6,14},{2,14},{2,8},LIFT,{16,7},{18,10},{18,12},{16,15})
};
#undef DRAWING
#undef LIFT

static void draw_menu_icon(int x,int y,int kind,uint16_t color){
 const IconDrawing *drawing=&menu_drawings[kind-ICON_CALENDAR];
 unsigned int i;
 for(i=1;i<drawing->count;i++){
  IconPoint a=drawing->points[i-1],b=drawing->points[i];
  if(a.x>=0&&b.x>=0)stroke(x+a.x,y+a.y,x+b.x,y+b.y,color);
 }
}
