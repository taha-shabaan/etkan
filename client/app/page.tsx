import Chat from "./chat/page";
import Quran from "./quran/page";
import Upload from "./upload/page";

export default function Home() {
  return (
    <div className="flex flex-col flex-1 items-center justify-center bg-zinc-50 font-sans dark:bg-black">
      <main className="flex flex-1 w-full max-w-3xl flex-col items-center justify-between py-32 px-16 bg-white dark:bg-black sm:items-start">
         
          <div className="fclex flex-col flex-1 items-center justify-center bg-zinc-50 font-sans dark:bg-black">
            <Upload/>
           </div>

          <div className="flex flex-col flex-1 items-center justify-center bg-zinc-50 font-sans dark:bg-black">
            <Chat/>
          </div>
          <div className="flex flex-col flex-1 items-center justify-center bg-zinc-50 font-sans dark:bg-black">
            <Quran/>
          </div>
      </main>
    </div>
  );
}
