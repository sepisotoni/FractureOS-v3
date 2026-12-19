/* Optional RGB565 screen sink, armed by the paired hub for one connection. */
#include <netinet/tcp.h>
#define MIRROR_TILE 16
#define MIRROR_COLS (W/MIRROR_TILE)
#define MIRROR_TILES (MIRROR_COLS*(H/MIRROR_TILE))
#define MIRROR_TILE_BYTES (MIRROR_TILE*MIRROR_TILE*2)
#define MIRROR_RECORD_BYTES (2+MIRROR_TILE_BYTES)
#define MIRROR_RGB332_TILE_BYTES (MIRROR_TILE*MIRROR_TILE)
#define MIRROR_RGB332_RECORD_BYTES (2+MIRROR_RGB332_TILE_BYTES)
#define MIRROR_SECRET_BYTES 32

static int mirror_listener=-1,mirror_peer=-1,mirror_authenticated,mirror_ack,mirror_compact,mirror_packet_rgb332,mirror_pending_ack;
static unsigned char mirror_header[6],mirror_secret[MIRROR_SECRET_BYTES],mirror_auth[MIRROR_SECRET_BYTES];
static unsigned char *mirror_records;
static uint16_t *mirror_frame;
static size_t mirror_used,mirror_wanted;
static int mirror_tile_count;
static double mirror_deadline;
static int mirror_busy(void){return mirror_listener>=0||mirror_peer>=0;}

static void mirror_release(void){
 if(mirror_peer>=0)close(mirror_peer);
 if(mirror_listener>=0)close(mirror_listener);
 mirror_peer=mirror_listener=-1;
 free(mirror_records);mirror_records=NULL;
 free(mirror_frame);mirror_frame=NULL;
 memset(mirror_secret,0,sizeof mirror_secret);
 memset(mirror_auth,0,sizeof mirror_auth);
 mirror_authenticated=mirror_ack=mirror_compact=mirror_packet_rgb332=mirror_pending_ack=0;
 mirror_used=mirror_wanted=0;
 mirror_deadline=0;
 dirty=1;
}
static void mirror_presented(void){
 if(!mirror_pending_ack)return;
 mirror_pending_ack=0;
 if(send(mirror_peer,"F",1,MSG_NOSIGNAL)!=1)mirror_release();
}
static int mirror_nonblock(int fd){
 int flags=fcntl(fd,F_GETFL,0);
 return flags>=0&&fcntl(fd,F_SETFL,flags|O_NONBLOCK)==0;
}
static int mirror_start(const char *key,int ack,int compact,int raw){
 const char *slash=strrchr(config_path,'/');
 char path[640],address[16];
 struct sockaddr_in local;
 socklen_t size=sizeof local;
 FILE *f;
 int fd,i;
 if(strlen(key)!=MIRROR_SECRET_BYTES||mirror_listener>=0||mirror_peer>=0)return 0;
 for(i=0;i<MIRROR_SECRET_BYTES;i++)if(hex_digit(key[i])<0)return 0;
 if(raw){
  strcpy(address,"127.0.0.1");i=1;
 }else{
  snprintf(path,sizeof path,"%.*s/device-ip",slash?(int)(slash-config_path):1,slash?config_path:".");
  f=fopen(path,"r");
  if(!f)return 0;
  i=fscanf(f,"%15s",address);
  fclose(f);
 }
 memset(&local,0,sizeof local);local.sin_family=AF_INET;
 if(i!=1||inet_pton(AF_INET,address,&local.sin_addr)!=1||!local.sin_addr.s_addr)return 0;
 if(raw)local.sin_port=htons(18747);
 fd=socket(AF_INET,SOCK_STREAM,0);
 if(fd<0)return 0;
 if(!mirror_nonblock(fd)||bind(fd,(struct sockaddr*)&local,sizeof local)||listen(fd,1)||
    getsockname(fd,(struct sockaddr*)&local,&size)){close(fd);return 0;}
 mirror_release();
 mirror_listener=fd;
 mirror_ack=ack;
 mirror_compact=compact;
 memcpy(mirror_secret,key,MIRROR_SECRET_BYTES);
 mirror_deadline=mono()+6;
 return ntohs(local.sin_port);
}
static unsigned int mirror_be16(const unsigned char *p){return (unsigned int)p[0]*256+p[1];}
static uint16_t mirror_rgb332_pixel(unsigned char value){
 unsigned int r=(value>>5)&7,g=(value>>2)&7,b=value&3;
 r=(r<<2)|(r>>1);g=(g<<3)|g;b=(b<<3)|(b<<1)|(b>>1);
 return (uint16_t)((r<<11)|(g<<5)|b);
}
static int mirror_commit(const unsigned char *records,int count,int rgb332){
 int i,row,col,prev=-1,record_bytes=rgb332?MIRROR_RGB332_RECORD_BYTES:MIRROR_RECORD_BYTES;
 if(count<0||count>MIRROR_TILES||(!mirror_frame&&count!=MIRROR_TILES))return 0;
 for(i=0;i<count;i++){
  unsigned int tile=mirror_be16(records+i*record_bytes);
  if(tile>=MIRROR_TILES||(int)tile<=prev)return 0;
  prev=(int)tile;
 }
 if(!mirror_frame){
  mirror_frame=malloc((size_t)W*H*2);
  if(!mirror_frame)return 0;
 }
 for(i=0;i<count;i++){
  const unsigned char *tile=records+i*record_bytes;
  unsigned int index=mirror_be16(tile);
  uint16_t *at=mirror_frame+(index/MIRROR_COLS)*MIRROR_TILE*W+(index%MIRROR_COLS)*MIRROR_TILE;
  for(row=0;row<MIRROR_TILE;row++){
   if(!rgb332)memcpy(at+row*W,tile+2+row*MIRROR_TILE*2,MIRROR_TILE*2);
   else for(col=0;col<MIRROR_TILE;col++)at[row*W+col]=mirror_rgb332_pixel(tile[2+row*MIRROR_TILE+col]);
  }
 }
 if(count)dirty=1;
 return 1;
}
/* A partial packet stays private until every tile is present and validated. */
static int mirror_read(unsigned char *dest,size_t length){
 ssize_t n=recv(mirror_peer,dest+mirror_used,length-mirror_used,0);
 if(n<0&&(errno==EAGAIN||errno==EWOULDBLOCK||errno==EINTR))return 0;
 if(n<=0)return -1;
 mirror_used+=(size_t)n;
 if(mirror_used!=length)return 0;
 mirror_used=0;
 return 1;
}
static void mirror_step(double now){
 int result,one=1;
 if(mirror_deadline&&now>=mirror_deadline){mirror_release();return;}
 if(mirror_pending_ack)return;
 if(mirror_peer<0&&mirror_listener>=0){
  int peer=accept(mirror_listener,NULL,NULL);
  if(peer<0)return;
  if(!mirror_nonblock(peer)){close(peer);return;}
  setsockopt(peer,IPPROTO_TCP,TCP_NODELAY,&one,sizeof one);
  mirror_peer=peer;
 }
 if(mirror_peer<0)return;
 if(!mirror_authenticated){
  result=mirror_read(mirror_auth,sizeof mirror_auth);
  if(!result)return;
  if(result<0||memcmp(mirror_auth,mirror_secret,sizeof mirror_auth)){
   close(mirror_peer);mirror_peer=-1;mirror_used=0;
   return;
  }
  close(mirror_listener);mirror_listener=-1;
  memset(mirror_secret,0,sizeof mirror_secret);memset(mirror_auth,0,sizeof mirror_auth);
  mirror_records=malloc((size_t)MIRROR_TILES*MIRROR_RECORD_BYTES);
  if(!mirror_records||send(mirror_peer,"OKAY",4,MSG_NOSIGNAL)!=4){mirror_release();return;}
  mirror_authenticated=1;
 }
 if(!mirror_wanted){
  result=mirror_read(mirror_header,sizeof mirror_header);
  if(!result)return;
  if(result<0){mirror_release();return;}
  if(!memcmp(mirror_header,"FRM1",4))mirror_packet_rgb332=0;
  else if(!memcmp(mirror_header,"FRM2",4)&&mirror_compact)mirror_packet_rgb332=1;
  else {mirror_release();return;}
  mirror_tile_count=mirror_be16(mirror_header+4);
  if(mirror_tile_count>MIRROR_TILES||(!mirror_frame&&mirror_tile_count!=MIRROR_TILES)){
   mirror_release();return;
  }
  mirror_wanted=(size_t)mirror_tile_count*(mirror_packet_rgb332?MIRROR_RGB332_RECORD_BYTES:MIRROR_RECORD_BYTES);
  if(!mirror_wanted){
   mirror_deadline=now+5;
   if(mirror_ack&&send(mirror_peer,"H",1,MSG_NOSIGNAL)!=1)mirror_release();
   return;
  }
 }
 result=mirror_read(mirror_records,mirror_wanted);
 if(result<0){mirror_release();return;}
 if(!result)return;
 if(!mirror_commit(mirror_records,mirror_tile_count,mirror_packet_rgb332)){mirror_release();return;}
 mirror_pending_ack=mirror_ack;
 mirror_wanted=0;mirror_deadline=now+5;
}
static void mirror_draw(void){
 memcpy(pixels,mirror_frame,sizeof pixels);
}
